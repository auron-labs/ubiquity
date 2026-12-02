# Built by scripts/parity.py --watchman-src, which passes the parity image it just built.
ARG PARITY_IMAGE
FROM rust:1.99.0-bookworm AS builder
RUN apt-get update && apt-get install -y --no-install-recommends libpcre2-dev pkg-config \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY Cargo.toml Cargo.lock ./
COPY crates ./crates
RUN cargo build --locked --release --bin watchman

FROM ${PARITY_IMAGE}
RUN apt-get update && apt-get install -y --no-install-recommends libpcre2-8-0 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=builder /src/target/release/watchman /usr/local/bin/watchman
ENV UNISON_WATCHMAN_BIN=/usr/local/bin/watchman
