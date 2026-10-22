#!/bin/sh
set -eu
ssh-keygen -A >/dev/null 2>&1
/usr/sbin/sshd
ssh-keyscan -H localhost > /home/parity/.ssh/known_hosts 2>/dev/null
chown parity:parity /home/parity/.ssh/known_hosts
gosu parity ssh -o BatchMode=yes -o ConnectTimeout=5 localhost true
# test2json keeps execution evidence on stdout; setup diagnostics go to stderr.
exec gosu parity go tool test2json -t -p github.com/aaronflorey/unison-rs/test/parity \
    /usr/local/bin/parity.test -test.v=test2json -test.timeout=15m "$@"
