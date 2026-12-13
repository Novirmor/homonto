# The compat lane's image: Go, git, and the latest OpenCode and Claude Code.
# scripts/compat.sh builds it with HARNESS_REFRESH set to today's date, so the
# harness layer is fetched again each day and the lane checks the latest
# releases (ADR 0098). No credential is ever needed: the tests run both
# harnesses against a scripted fake model.
FROM golang:1.26.12-bookworm

RUN apt-get update && apt-get install -y --no-install-recommends \
      curl ca-certificates git unzip \
    && rm -rf /var/lib/apt/lists/*

ENV HOME=/root
ARG HARNESS_REFRESH=unset
RUN echo "harnesses fetched for ${HARNESS_REFRESH}" \
    && curl -fsSL https://opencode.ai/v2/install | bash \
    && curl -fsSL https://claude.ai/install.sh | bash
ENV PATH="/root/.opencode/bin:/root/.local/bin:${PATH}"
RUN opencode --version && claude --version

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

ENTRYPOINT ["go", "test", "-tags", "compat", "-count=1", "-v", "./test/compat"]
