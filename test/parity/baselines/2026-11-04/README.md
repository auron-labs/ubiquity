# Clean-main baseline, 2026-11-04

Tested commit: `158b25e` (use the full revision in `summary.json`). No working
tree modifications. Upstream is the pinned v2.53.8 image described in the summary.

**All 1,670 leaf tests passed, zero skipped, across two shards covering all 117
registered top-level tests.** This is not a claim that the first invocation of
the runner passed: it exceeded its 25-minute process deadline during
`TestUnicodeFilenames`. That incomplete attempt is retained verbatim, including
the timeout/panic. It is NOT an expected failure or a parity mismatch waiver.

The 105 fully completed top-level groups from that attempt were retained. The
incomplete group and 11 not-yet-started groups were restarted in the **identical
image**, with a 60-minute deadline. All 12 groups passed. Failed/incomplete
partial groups are never counted as passes; their entire group is replaced by
its independently successful rerun. Each scenario owns isolated replicas and
archives. `registered-tests.json` was obtained from that same binary's
`-test.list=^Test`; the union is checked against it, not inferred from counts.

Commands:

```sh
# Original pristine-main invocation (exceeded the default 25m deadline):
python3 scripts/parity.py
# List registered top-level tests in the same image:
docker run --rm --init --network=none unison-parity:2.53.8 '-test.list=^Test'
# Rerun the incomplete/unstarted groups:
docker run --rm --init --network=none unison-parity:2.53.8 \
  '-test.run=^(TestUnicodeFilenames|TestUnsafeFastcheck|TestBackupXattrParity|TestUpstreamMoves|TestUpstreamSSHMoves|TestUpstreamScenarios|TestUpstreamUnsafeFastcheck|TestUpstreamSSHUnsafeFastcheck|TestUpstreamSSHScenarios|TestReferenceSelftest|TestReferenceSSHSelftest|TestLiveXattrs)$' \
  -test.timeout=60m
```

The image ID in `summary.json` was verified unchanged between shards. Source
SHA-256 digests are of **uncompressed** event bytes; gzip timestamps are zero.
`full-attempt.events.jsonl.gz` and `remaining.events.jsonl.gz` retain the actual
streams, not a rewritten green transcript. `summary.json` and the mismatch
ledger explicitly distinguish completed corpus coverage from the initial
runner's FAIL/INCOMPLETE status.

Reproduce the coverage/count check from the repository root:

```sh
python3 - <<'PY'
import gzip, hashlib, json, sys
from pathlib import Path
sys.path.insert(0, 'scripts')
from parity import summarize
base = Path('test/parity/baselines/2026-11-04')
summary = json.loads((base / 'summary.json').read_text())
streams = []
for source in summary['sources']:
    data = gzip.decompress(Path(source['events']).read_bytes())
    assert hashlib.sha256(data).hexdigest() == source['uncompressed_sha256']
    streams.append([json.loads(line) for line in data.splitlines()])
completed = [{e['Test'] for e in events if e.get('Action') == 'pass'
              and 'Test' in e and '/' not in e['Test']} for events in streams]
assert not completed[0] & completed[1]
assert completed[0] | completed[1] == set(json.loads((base / 'registered-tests.json').read_text()))
selected = [e for e in streams[0] if e.get('Test', '').split('/')[0] in completed[0]]
result = summarize(selected + streams[1], summary['sources'][1]['exit_code'])
assert result['passed'] and result['counts'] == summary['counts']
print(result['counts'])
PY
```

The runner now defaults to 60m, supports `--timeout` for either execution mode,
and records it. A future clean full run can use `python3 scripts/parity.py
--timeout 60m` without sharding. No expected failures were added. This baseline
predates the new random-history and release-only fault probes; their findings
are not silently included in this green corpus count.
