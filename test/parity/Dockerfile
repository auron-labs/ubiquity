FROM golang:1.26.0-bookworm

RUN apt-get update && apt-get install -y --no-install-recommends \
    ocaml-nox make gcc libc6-dev git openssh-server rsync gosu acl libnss-wrapper \
    && rm -rf /var/lib/apt/lists/*
ARG UNISON_COMMIT=36bdb88f96477d121d5d7b49a93fc5e316b6534c
# scripts/parity.py records this label as the tested reference.
LABEL unison.reference="Unison 2.53.8 ($UNISON_COMMIT)"
RUN git clone --depth 1 --branch v2.53.8 https://github.com/bcpierce00/unison.git /opt/unison-src \
    && test "$(git -C /opt/unison-src rev-parse HEAD)" = "$UNISON_COMMIT" \
    && make -C /opt/unison-src tui \
    && cp /opt/unison-src/src/unison /usr/local/bin/unison-ref \
    && /usr/local/bin/unison-ref -version

SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN case "$(dpkg --print-architecture)" in \
      amd64) asset=amd64; checksum=3180b62da95c0cad1d904e9bb6c5f4a8f9032413c21e53194bb91ff1ee5f3211 ;; \
      arm64) asset=aarch64; checksum=a76d2dd47da435a8f911b0347373f47c7e59ea54fb75ff846d20b8df10dba058 ;; \
      *) exit 1 ;; \
    esac \
    && curl -fsSL "https://github.com/apple/pkl/releases/download/0.32.1/pkl-linux-$asset" -o /usr/local/bin/pkl \
    && echo "$checksum  /usr/local/bin/pkl" | sha256sum -c - \
    && chmod 755 /usr/local/bin/pkl

RUN case "$(dpkg --print-architecture)" in \
      amd64) asset=x86_64; checksum=c7096f55a1cdb58c46bc4bdb27f8b5e246f07a5324a904c5ccd1b0351df0466b ;; \
      arm64) asset=aarch64; checksum=0ca5ade3c404ea69434362d93b2827025f81fe0147751d7e0d15578844f6b683 ;; \
      *) exit 1 ;; \
    esac \
    && curl -fsSL "https://github.com/microsoft/tui-test/releases/download/0.1.0/tui-test-$asset-unknown-linux-gnu.tar.gz" -o /tmp/tui-test.tar.gz \
    && echo "$checksum  /tmp/tui-test.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/tui-test.tar.gz -C /usr/local/bin tui-test \
    && rm /tmp/tui-test.tar.gz \
    && tui-test --version

WORKDIR /work
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY pkl ./pkl
RUN go build -o /usr/local/bin/unison-go ./cmd/unison
COPY test/parity ./test/parity
ARG PARITY_TAGS=""
RUN go test -tags "$PARITY_TAGS" -c -o /usr/local/bin/parity.test ./test/parity

RUN useradd --create-home --shell /bin/sh --groups nogroup parity \
    && useradd --create-home --shell /bin/sh replica \
    && passwd -d parity \
    && passwd -d replica \
    && mkdir -p /run/sshd /home/parity/.ssh \
    && ssh-keygen -q -t ed25519 -N '' -f /home/parity/.ssh/id_ed25519 \
    && cp /home/parity/.ssh/id_ed25519.pub /home/parity/.ssh/authorized_keys \
    && chmod 700 /home/parity/.ssh \
    && chmod 600 /home/parity/.ssh/authorized_keys \
    && chown -R parity:parity /home/parity /work \
    && mkdir -p /home/replica/.ssh \
    && cp /home/parity/.ssh/authorized_keys /home/replica/.ssh/authorized_keys \
    && chmod 700 /home/replica/.ssh \
    && chmod 600 /home/replica/.ssh/authorized_keys \
    && chown -R replica:replica /home/replica/.ssh \
    && printf 'PasswordAuthentication no\nPermitRootLogin no\nAllowUsers parity replica\n' > /etc/ssh/sshd_config.d/parity.conf
RUN gosu parity pkl download-package package://pkg.pkl-lang.org/pkl-go/pkl.golang@0.14.0
ENV UNISON_REF_BIN=/usr/local/bin/unison-ref UNISON_GO_BIN=/usr/local/bin/unison-go
ENTRYPOINT ["/bin/sh", "/work/test/parity/docker-entrypoint.sh"]
