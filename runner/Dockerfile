ARG UBUNTU_BASE=docker.io/library/ubuntu:24.04@sha256:562111b88caa79c71391c0c4d3c2114a7d5c35915c20561fd893cb1e07929e6b
FROM ${UBUNTU_BASE} AS python-source
ARG PYTHON_MINOR=3.12
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl
RUN set -eu; \
    case "$PYTHON_MINOR:$(uname -m)" in \
      3.12:x86_64) version=3.12.16; digest=7e1adaea26c959d13aa1120be1ae62a1ea1bb52adcb382679fffe9217e22adff ;; \
      3.12:aarch64) version=3.12.16; digest=518e24b37e356775d82d5609cd9d48e27e211381a39ae416381ba696bf76c25c ;; \
      3.13:x86_64) version=3.13.18; digest=b56ceb4fc1d8f0c49b7bd4dc91cd176bad7b86a88b9fc509bae6b10b3ee36692 ;; \
      3.13:aarch64) version=3.13.18; digest=300d388cef58ff23f101e1a41512dc51db9adae136b138c61af9ae1b1d9703a7 ;; \
      *) echo "Unsupported Python version or architecture" >&2; exit 1 ;; \
    esac; \
    release=20261124; \
    url="https://github.com/astral-sh/python-build-standalone/releases/download/$release/cpython-${version}%2B${release}-$(uname -m)-unknown-linux-gnu-install_only_stripped.tar.gz"; \
    curl --fail --silent --show-error --location --retry 3 --max-time 120 "$url" --output /tmp/python.tar.gz; \
    printf '%s  /tmp/python.tar.gz\n' "$digest" | sha256sum -c; \
    mkdir /candidate; \
    tar xzf /tmp/python.tar.gz -C /candidate

FROM ${UBUNTU_BASE}
ARG PYTHON_MINOR=3.12
LABEL org.breakguard.python=${PYTHON_MINOR}
ENV PATH=/opt/python/bin:$PATH PYTHONDONTWRITEBYTECODE=1 PIP_NO_CACHE_DIR=1 PIP_DISABLE_PIP_VERSION_CHECK=1
RUN apt-get update && apt-get upgrade -y --no-install-recommends && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=python-source /candidate/python /opt/python
COPY build-requirements.txt run.py /opt/breakguard/
RUN python -m pip install --no-cache-dir --require-hashes -r /opt/breakguard/build-requirements.txt
USER 10001:10001
ENTRYPOINT ["python", "/opt/breakguard/run.py"]
