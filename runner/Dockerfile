ARG PYTHON_BASE=docker.io/library/python:3.12-slim@sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b
FROM ${PYTHON_BASE}
ARG PYTHON_MINOR=3.12
LABEL org.breakguard.python=${PYTHON_MINOR}

ENV PYTHONDONTWRITEBYTECODE=1 PIP_NO_CACHE_DIR=1 PIP_DISABLE_PIP_VERSION_CHECK=1
RUN apt-get update && apt-get upgrade -y --no-install-recommends && rm -rf /var/lib/apt/lists/*
COPY build-requirements.txt /opt/breakguard/build-requirements.txt
RUN python -m pip install --no-cache-dir --require-hashes -r /opt/breakguard/build-requirements.txt
COPY run.py /opt/breakguard/run.py
RUN chmod 0444 /opt/breakguard/run.py
USER 10001:10001
ENTRYPOINT ["python", "/opt/breakguard/run.py"]
