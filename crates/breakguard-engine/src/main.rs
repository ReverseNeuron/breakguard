use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use std::collections::BTreeMap;
use std::io::{self, Read};

const VERSION: &str = "1.1";
const MAX_INPUT: u64 = 4 * 1024 * 1024;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    protocol_version: String,
    project: String,
    baseline: Run,
    candidate: Run,
    #[serde(default)]
    attempts: Vec<Attempt>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Attempt {
    baseline: Run,
    candidate: Run,
}

#[derive(Clone, Deserialize)]
#[serde(deny_unknown_fields)]
struct Run {
    phases: Vec<Phase>,
    #[serde(default)]
    junit: Option<JUnit>,
}

#[derive(Clone, Deserialize)]
#[serde(deny_unknown_fields)]
struct JUnit {
    status: String,
    collected: u64,
    passed: u64,
    failed: u64,
    skipped: u64,
    cases: Vec<TestCase>,
}

#[derive(Clone, Deserialize)]
#[serde(deny_unknown_fields)]
struct TestCase {
    suite: String,
    #[serde(rename = "class")]
    class_name: String,
    name: String,
    status: String,
}

#[derive(Clone, Deserialize)]
#[serde(deny_unknown_fields)]
struct Phase {
    name: String,
    status: String,
    exit_code: Option<i32>,
}

#[derive(Serialize)]
struct Response {
    protocol_version: &'static str,
    classification: &'static str,
    complete: bool,
    findings: Vec<Finding>,
    coverage: Coverage,
}

#[derive(Serialize)]
struct Coverage {
    mode: &'static str,
    test_count: Option<u64>,
    note: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    passed: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    failed: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    skipped: Option<u64>,
}

#[derive(Serialize)]
struct Finding {
    rule_id: &'static str,
    severity: &'static str,
    stage: String,
    fingerprint: String,
    message: String,
}

fn phase<'a>(run: &'a Run, name: &str) -> Option<&'a Phase> {
    run.phases.iter().find(|p| p.name == name)
}

fn fingerprint(project: &str, stage: &str, rule: &str) -> String {
    let mut hash = Sha256::new();
    for part in [project, stage, rule] {
        hash.update((part.len() as u64).to_be_bytes());
        hash.update(part.as_bytes());
    }
    format!("{:x}", hash.finalize())
}

fn valid_junit(j: &JUnit) -> bool {
    let total = j
        .passed
        .checked_add(j.failed)
        .and_then(|n| n.checked_add(j.skipped));
    if j.status != "valid"
        || j.collected == 0
        || j.collected > 5000
        || j.cases.len() as u64 != j.collected
        || total != Some(j.collected)
    {
        return false;
    }
    let mut seen = BTreeMap::new();
    for c in &j.cases {
        if c.name.is_empty()
            || !["passed", "failed", "skipped"].contains(&c.status.as_str())
            || seen
                .insert((&c.suite, &c.class_name, &c.name), true)
                .is_some()
        {
            return false;
        }
    }
    true
}

fn compare(req: Request) -> Result<Response, String> {
    if req.protocol_version != VERSION && req.protocol_version != "1.0" {
        return Err(format!(
            "unsupported protocol version {}",
            req.protocol_version
        ));
    }
    if req.project.is_empty() {
        return Err("project identity is empty".into());
    }
    if !req.attempts.is_empty() {
        if req.attempts.len() < 2 || req.attempts.len() > 5 {
            return Err("confirmation attempt count is outside 2..5".into());
        }
        let mut responses = Vec::new();
        for attempt in &req.attempts {
            responses.push(compare(Request {
                protocol_version: VERSION.into(),
                project: req.project.clone(),
                baseline: attempt.baseline.clone(),
                candidate: attempt.candidate.clone(),
                attempts: Vec::new(),
            })?);
        }
        let first = responses.remove(0);
        let signature = serde_json::to_string(&first).map_err(|e| e.to_string())?;
        if responses
            .iter()
            .all(|r| serde_json::to_string(r).ok().as_ref() == Some(&signature))
        {
            return Ok(first);
        }
        let rule_id = "BG-UNSTABLE";
        return Ok(Response {
            protocol_version: VERSION,
            classification: "inconclusive",
            complete: false,
            findings: vec![Finding {
                rule_id,
                severity: "medium",
                stage: "confirmation".into(),
                fingerprint: fingerprint(&req.project, "confirmation", rule_id),
                message: "paired confirmation attempts disagree".into(),
            }],
            coverage: Coverage {
                mode: "command",
                test_count: None,
                note: "confirmation attempts disagree; inspect retained attempts".into(),
                passed: None,
                failed: None,
                skipped: None,
            },
        });
    }
    for run in [&req.baseline, &req.candidate] {
        for (i, item) in run.phases.iter().enumerate() {
            if !["install", "pip_check", "test"].contains(&item.name.as_str())
                || !["passed", "failed", "timeout", "limit", "not_run"]
                    .contains(&item.status.as_str())
                || run.phases[..i].iter().any(|prior| prior.name == item.name)
            {
                return Err(format!("invalid or duplicate phase {}", item.name));
            }
            if item.status == "failed" && item.exit_code.is_none() {
                return Err(format!("failed phase {} lacks exit code", item.name));
            }
            if item.status == "passed" && item.exit_code != Some(0) {
                return Err(format!("passed phase {} lacks exit code 0", item.name));
            }
            if item.status == "not_run" && item.exit_code.is_some() {
                return Err(format!("not-run phase {} has an exit code", item.name));
            }
        }
    }

    let mut findings = Vec::new();
    let mut incomplete = false;
    let mut improvement = false;
    let mut junit_coverage = None;
    for stage in ["install", "pip_check", "test"] {
        let baseline = phase(&req.baseline, stage);
        let candidate = phase(&req.candidate, stage);
        let (Some(baseline), Some(candidate)) = (baseline, candidate) else {
            incomplete = true;
            break;
        };
        if stage == "test" {
            match (&req.baseline.junit, &req.candidate.junit) {
                (Some(b), Some(c))
                    if valid_junit(b)
                        && valid_junit(c)
                        && ((baseline.status == "passed") == (b.failed == 0))
                        && ((candidate.status == "passed") == (c.failed == 0))
                        && ["passed", "failed"].contains(&baseline.status.as_str())
                        && ["passed", "failed"].contains(&candidate.status.as_str()) =>
                {
                    junit_coverage = Some((c.collected, c.passed, c.failed, c.skipped));
                    let base: BTreeMap<_, _> = b
                        .cases
                        .iter()
                        .map(|x| ((&x.suite, &x.class_name, &x.name), &x.status))
                        .collect();
                    let cand: BTreeMap<_, _> = c
                        .cases
                        .iter()
                        .map(|x| ((&x.suite, &x.class_name, &x.name), &x.status))
                        .collect();
                    for (key, before) in &base {
                        let id = format!("{}::{}::{}", key.0, key.1, key.2);
                        match cand.get(key) {
                            None => {
                                incomplete = true;
                                let rule_id = "BG-CASE-MISSING";
                                findings.push(Finding {
                                    rule_id,
                                    severity: "medium",
                                    stage: "test".into(),
                                    fingerprint: fingerprint(&req.project, &id, rule_id),
                                    message: format!("candidate omitted baseline test: {id}"),
                                });
                            }
                            Some(after) if *before == "passed" && **after == "failed" => {
                                let rule_id = "BG-CASE-REGRESSION";
                                findings.push(Finding {
                                    rule_id,
                                    severity: "high",
                                    stage: "test".into(),
                                    fingerprint: fingerprint(&req.project, &id, rule_id),
                                    message: format!("candidate-only test failure: {id}"),
                                });
                            }
                            Some(after) if *before == "failed" && **after == "passed" => {
                                improvement = true;
                                let rule_id = "BG-CASE-IMPROVEMENT";
                                findings.push(Finding {
                                    rule_id,
                                    severity: "info",
                                    stage: "test".into(),
                                    fingerprint: fingerprint(&req.project, &id, rule_id),
                                    message: format!(
                                        "candidate passes formerly failing test: {id}"
                                    ),
                                });
                            }
                            Some(after) if *before == "failed" && **after == "failed" => {
                                incomplete = true;
                                let rule_id = "BG-CASE-PREEXISTING";
                                findings.push(Finding {
                                    rule_id,
                                    severity: "info",
                                    stage: "test".into(),
                                    fingerprint: fingerprint(&req.project, &id, rule_id),
                                    message: format!("test fails on both sides: {id}"),
                                });
                            }
                            Some(after) if **after == "skipped" => {
                                incomplete = true;
                                let rule_id = "BG-CASE-SKIPPED";
                                findings.push(Finding {
                                    rule_id,
                                    severity: "info",
                                    stage: "test".into(),
                                    fingerprint: fingerprint(&req.project, &id, rule_id),
                                    message: format!("candidate skipped test: {id}"),
                                });
                            }
                            _ => {}
                        }
                    }
                    for key in cand.keys().filter(|key| !base.contains_key(*key)) {
                        incomplete = true;
                        let id = format!("{}::{}::{}", key.0, key.1, key.2);
                        let rule_id = "BG-CASE-ADDED";
                        findings.push(Finding {
                            rule_id,
                            severity: "info",
                            stage: "test".into(),
                            fingerprint: fingerprint(&req.project, &id, rule_id),
                            message: format!(
                                "candidate added test outside baseline inventory: {id}"
                            ),
                        });
                    }
                    if b.failed > 0 && c.failed > 0 && findings.is_empty() {
                        incomplete = true;
                    }
                    break;
                }
                (Some(_), _) | (_, Some(_)) => incomplete = true,
                _ => {}
            }
        }
        match (baseline.status.as_str(), candidate.status.as_str()) {
            ("passed", "passed") => continue,
            ("passed", "failed") => {
                let rule_id = if stage == "test" {
                    "BG-TEST-REGRESSION"
                } else {
                    "BG-INSTALL-REGRESSION"
                };
                findings.push(Finding {
                    rule_id,
                    severity: "high",
                    stage: stage.into(),
                    fingerprint: fingerprint(&req.project, stage, rule_id),
                    message: format!("candidate-only {stage} failure; baseline passed"),
                });
                break;
            }
            ("failed", "passed") => {
                improvement = true;
                incomplete = true;
                break;
            }
            _ => {
                incomplete = true;
                break;
            }
        }
    }
    let classification = if findings.iter().any(|finding| finding.severity == "high") {
        "regression"
    } else if improvement {
        "improvement"
    } else if incomplete {
        "inconclusive"
    } else {
        "no_regression_detected"
    };
    Ok(Response {
        protocol_version: VERSION,
        classification,
        complete: !incomplete,
        findings,
        coverage: if let Some((total, passed, failed, skipped)) = junit_coverage {
            Coverage {
                mode: "junit",
                test_count: Some(total),
                note: "structured test inventory".into(),
                passed: Some(passed),
                failed: Some(failed),
                skipped: Some(skipped),
            }
        } else {
            Coverage {
                mode: "command",
                test_count: None,
                note: if req.baseline.junit.is_some() || req.candidate.junit.is_some() {
                    format!("JUnit evidence incomplete: baseline={}, candidate={}; test count and per-test attribution unavailable",
                        req.baseline.junit.as_ref().map_or("missing", |j| j.status.as_str()),
                        req.candidate.junit.as_ref().map_or("missing", |j| j.status.as_str()))
                } else {
                    "test count and per-test coverage are unknown".into()
                },
                passed: None,
                failed: None,
                skipped: None,
            }
        },
    })
}

fn run() -> Result<(), String> {
    let mut input = Vec::new();
    io::stdin()
        .take(MAX_INPUT + 1)
        .read_to_end(&mut input)
        .map_err(|e| e.to_string())?;
    if input.len() as u64 > MAX_INPUT {
        return Err("protocol input exceeds 4 MiB".into());
    }
    let request: Request = serde_json::from_slice(&input).map_err(|e| e.to_string())?;
    let response = compare(request)?;
    serde_json::to_writer(io::stdout(), &response).map_err(|e| e.to_string())?;
    println!();
    Ok(())
}

fn main() {
    if std::env::args().len() == 2 && std::env::args().nth(1).as_deref() == Some("--version") {
        println!(
            "breakguard-engine {} (protocol {})",
            env!("CARGO_PKG_VERSION"),
            VERSION
        );
        return;
    }
    if let Err(err) = run() {
        eprintln!("breakguard-engine: {err}");
        std::process::exit(2);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn request(b: &str, c: &str) -> Request {
        let make = |status: &str| Run {
            phases: vec![
                Phase {
                    name: "install".into(),
                    status: "passed".into(),
                    exit_code: Some(0),
                },
                Phase {
                    name: "pip_check".into(),
                    status: "passed".into(),
                    exit_code: Some(0),
                },
                Phase {
                    name: "test".into(),
                    status: status.into(),
                    exit_code: Some(if status == "passed" { 0 } else { 1 }),
                },
            ],
            junit: None,
        };
        Request {
            protocol_version: VERSION.into(),
            project: "fixture".into(),
            baseline: make(b),
            candidate: make(c),
            attempts: Vec::new(),
        }
    }

    #[test]
    fn candidate_only_failure_is_stable() {
        let one = serde_json::to_vec(&compare(request("passed", "failed")).unwrap()).unwrap();
        let two = serde_json::to_vec(&compare(request("passed", "failed")).unwrap()).unwrap();
        assert_eq!(one, two);
        assert!(String::from_utf8(one)
            .unwrap()
            .contains("BG-TEST-REGRESSION"));
    }

    #[test]
    fn both_failed_is_inconclusive() {
        let result = compare(request("failed", "failed")).unwrap();
        assert_eq!(result.classification, "inconclusive");
        assert!(!result.complete);
    }

    #[test]
    fn clean_is_scoped() {
        let result = compare(request("passed", "passed")).unwrap();
        assert_eq!(result.classification, "no_regression_detected");
        assert_eq!(result.coverage.test_count, None);
    }

    #[test]
    fn shared_protocol_fixtures() {
        let valid: Request = serde_json::from_str(include_str!(
            "../../../fixtures/protocol-request-valid.json"
        ))
        .unwrap();
        assert_eq!(compare(valid).unwrap().classification, "regression");
        let invalid: Request = serde_json::from_str(include_str!(
            "../../../fixtures/protocol-request-invalid.json"
        ))
        .unwrap();
        assert!(compare(invalid).is_err());
    }

    #[test]
    fn improvement_is_not_a_regression() {
        let result = compare(request("failed", "passed")).unwrap();
        assert_eq!(result.classification, "improvement");
        assert!(!result.complete);
        assert!(result.findings.is_empty());
    }

    #[test]
    fn candidate_install_failure_is_classified() {
        let mut req = request("passed", "passed");
        req.candidate.phases[0].status = "failed".into();
        req.candidate.phases[0].exit_code = Some(1);
        req.candidate.phases[1].status = "not_run".into();
        req.candidate.phases[1].exit_code = None;
        req.candidate.phases[2].status = "not_run".into();
        req.candidate.phases[2].exit_code = None;
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "regression");
        assert_eq!(result.findings[0].rule_id, "BG-INSTALL-REGRESSION");
    }

    #[test]
    fn timeout_is_inconclusive() {
        let mut req = request("passed", "passed");
        req.candidate.phases[2].status = "timeout".into();
        req.candidate.phases[2].exit_code = None;
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "inconclusive");
    }

    fn junit(cases: &[(&str, &str)]) -> JUnit {
        JUnit {
            status: "valid".into(),
            collected: cases.len() as u64,
            passed: cases.iter().filter(|(_, s)| *s == "passed").count() as u64,
            failed: cases.iter().filter(|(_, s)| *s == "failed").count() as u64,
            skipped: cases.iter().filter(|(_, s)| *s == "skipped").count() as u64,
            cases: cases
                .iter()
                .map(|(name, status)| TestCase {
                    suite: "suite".into(),
                    class_name: "Case".into(),
                    name: (*name).into(),
                    status: (*status).into(),
                })
                .collect(),
        }
    }

    #[test]
    fn case_level_regression_is_deterministic() {
        let mut req = request("passed", "failed");
        req.baseline.junit = Some(junit(&[("a", "passed"), ("b", "passed")]));
        req.candidate.junit = Some(junit(&[("b", "failed"), ("a", "passed")]));
        let first = serde_json::to_string(&compare(req).unwrap()).unwrap();
        assert!(first.contains("BG-CASE-REGRESSION"));
        assert!(first.contains("\"test_count\":2"));
        let mut reordered = request("passed", "failed");
        reordered.baseline.junit = Some(junit(&[("b", "passed"), ("a", "passed")]));
        reordered.candidate.junit = Some(junit(&[("a", "passed"), ("b", "failed")]));
        let second = serde_json::to_string(&compare(reordered).unwrap()).unwrap();
        assert_eq!(first, second);
    }

    #[test]
    fn missing_and_zero_junit_are_incomplete() {
        let mut req = request("passed", "passed");
        req.baseline.junit = Some(junit(&[("a", "passed")]));
        req.candidate.junit = Some(junit(&[("b", "passed")]));
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "inconclusive");
        assert!(!result.complete);
        assert!(result
            .findings
            .iter()
            .any(|f| f.rule_id == "BG-CASE-MISSING"));
        let mut req = request("passed", "passed");
        req.baseline.junit = Some(junit(&[("a", "passed")]));
        req.candidate.junit = Some(junit(&[]));
        assert_eq!(compare(req).unwrap().classification, "inconclusive");
    }

    #[test]
    fn contradictory_junit_is_incomplete() {
        let mut req = request("passed", "passed");
        req.baseline.junit = Some(junit(&[("a", "passed")]));
        req.candidate.junit = Some(junit(&[("a", "failed")]));
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "inconclusive");
        assert!(!result.complete);
    }

    #[test]
    fn preexisting_and_improved_cases_are_not_regressions() {
        let mut req = request("failed", "failed");
        req.baseline.junit = Some(junit(&[("a", "failed"), ("b", "failed")]));
        req.candidate.junit = Some(junit(&[("a", "failed"), ("b", "failed")]));
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "inconclusive");
        assert_eq!(
            result
                .findings
                .iter()
                .filter(|f| f.rule_id == "BG-CASE-PREEXISTING")
                .count(),
            2
        );

        let mut req = request("failed", "passed");
        req.baseline.junit = Some(junit(&[("a", "failed")]));
        req.candidate.junit = Some(junit(&[("a", "passed")]));
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "improvement");
        assert_eq!(result.findings[0].rule_id, "BG-CASE-IMPROVEMENT");
    }

    #[test]
    fn malformed_and_duplicate_evidence_never_look_clean() {
        for status in [
            "missing",
            "invalid",
            "oversized",
            "duplicate",
            "zero_tests",
            "contradictory",
        ] {
            let mut req = request("passed", "passed");
            req.baseline.junit = Some(junit(&[("a", "passed")]));
            let mut candidate = junit(&[("a", "passed")]);
            candidate.status = status.into();
            req.candidate.junit = Some(candidate);
            let result = compare(req).unwrap();
            assert_eq!(result.classification, "inconclusive", "{status}");
            assert!(!result.complete);
        }
    }

    #[test]
    fn paired_confirmation_disagreement_is_unstable() {
        let mut req = request("passed", "passed");
        let clean = request("passed", "passed");
        let regression = request("passed", "failed");
        req.attempts = vec![
            Attempt {
                baseline: clean.baseline,
                candidate: clean.candidate,
            },
            Attempt {
                baseline: regression.baseline,
                candidate: regression.candidate,
            },
        ];
        let result = compare(req).unwrap();
        assert_eq!(result.classification, "inconclusive");
        assert!(!result.complete);
        assert_eq!(result.findings[0].rule_id, "BG-UNSTABLE");
    }

    #[test]
    fn mutated_protocol_input_never_panics() {
        let fixture = include_bytes!("../../../fixtures/protocol-request-valid.json");
        for index in 0..fixture.len() {
            for replacement in [0, b'"', b'{', 0xff] {
                let mut input = fixture.to_vec();
                input[index] = replacement;
                if let Ok(req) = serde_json::from_slice::<Request>(&input) {
                    let _ = compare(req);
                }
            }
        }
    }
}
