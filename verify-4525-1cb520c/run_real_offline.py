#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time
import urllib.request

HERE = Path(__file__).resolve().parent
SERVER = Path("/private/var/folders/f0/y3512xfn3vn334b7kcc6_hzw0000gn/T/opencode/voxt-verify-4525/runtime/bin/moss_transcribe_diarize_server")
MODEL = Path("/Users/shuohuang/.cache/huggingface/hub/models--OpenMOSS-Team--MOSS-Transcribe-Diarize/snapshots/704aa4a9c304e8520be88901e0d1960158ef5b15")
DRAFT = Path("/Users/shuohuang/.cache/huggingface/hub/models--wilsonzheng0327--MOSS-Transcribe-Diarize-dflash/snapshots/2e3f00b0932112e4f92a4ef67a4cd60ee855056c")
WAV = Path("/Users/shuohuang/voxt-dev-setup/3043/uiux/shots/verify-4389/synthetic-preview.wav")
SCHEMA = [
    "event", "window_id", "audio_sample_count", "transcribe_started_at_ms",
    "transcribe_at_ms", "verify_round_count", "proposed_draft_token_count",
    "accepted_draft_token_count", "prompt_embeddings_ms", "prefill_ms",
    "decode_rounds_ms", "chunk_result_ms",
]
FORBIDDEN = {"text", "prompt", "speaker", "segments", "kind", "min_preview_samples"}


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def run_request(name, port, draft):
    log_path = HERE / f"real-{name}-server.log"
    response_path = HERE / f"real-{name}-response.json"
    args = [str(SERVER), "--model-path", str(MODEL), "--host", "127.0.0.1", "--port", str(port)]
    if draft:
        args += ["--draft-model-path", str(DRAFT)]
    env = os.environ.copy()
    env.update(HF_HUB_OFFLINE="1", TRANSFORMERS_OFFLINE="1")
    with log_path.open("w") as log:
        process = subprocess.Popen(args, stdout=log, stderr=subprocess.STDOUT, env=env)
        try:
            deadline = time.monotonic() + 180
            while True:
                require(process.poll() is None, f"{name}: server exited {process.returncode}; {log_path.read_text()[-3000:]}")
                try:
                    with urllib.request.urlopen(f"http://127.0.0.1:{port}/health", timeout=1) as response:
                        health = json.load(response)
                    if health.get("status") == "healthy":
                        break
                except Exception:
                    pass
                require(time.monotonic() < deadline, f"{name}: model load timeout")
                time.sleep(0.25)
            request = subprocess.run([
                "curl", "--fail-with-body", "--silent", "--show-error", "--max-time", "240",
                "-F", f"file=@{WAV};type=audio/wav", "-F", "model=moss_transcribe_diarize",
                "-F", "response_format=json", "-F", "max_new_tokens=96",
                "-F", "stop_at_end_of_text=true", "-F", "stop_on_token_loop=true",
                f"http://127.0.0.1:{port}/v1/audio/transcriptions",
            ], text=True, capture_output=True, timeout=250)
            response_path.write_text(request.stdout + request.stderr)
            require(request.returncode == 0, f"{name}: HTTP failed: {request.stdout}{request.stderr}")
            result = json.loads(request.stdout)
            require(isinstance(result.get("text"), str), f"{name}: response has no transcript: {result}")
        finally:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
    timing = []
    for line in log_path.read_text().splitlines():
        try:
            value = json.loads(line)
        except json.JSONDecodeError:
            continue
        if value.get("event") == "moss_offline_final_timing":
            timing.append(value)
    evidence = {
        "timing": timing,
        "response_sha256": hashlib.sha256(response_path.read_bytes()).hexdigest(),
        "server_exit": process.returncode,
    }
    require(len(timing) == 1, f"{name}: expected one offline Final timing event, got {timing}; log={log_path.read_text()[-3000:]}")
    event = timing[0]
    require(list(event) == SCHEMA, f"{name}: schema/order {list(event)}")
    require(not FORBIDDEN.intersection(event), f"{name}: content key leaked {event}")
    require(event["window_id"] == 0 and event["audio_sample_count"] > 0, f"{name}: audio metadata {event}")
    require(type(event["transcribe_started_at_ms"]) is int and type(event["transcribe_at_ms"]) is int, f"{name}: timestamp types {event}")
    require(0 < event["transcribe_started_at_ms"] <= event["transcribe_at_ms"], f"{name}: time order {event}")
    require(all(type(event[key]) in (int, float) and event[key] >= 0 for key in SCHEMA[8:]), f"{name}: invalid stages {event}")
    require(event["prompt_embeddings_ms"] > 0, f"{name}: embeddings not measured {event}")
    if draft:
        require(event["verify_round_count"] > 0 and event["proposed_draft_token_count"] > 0, f"{name}: DFlash counters absent {event}")
        require(0 <= event["accepted_draft_token_count"] <= event["proposed_draft_token_count"], f"{name}: invalid accepted count {event}")
    else:
        require(all(event[key] == 0 for key in SCHEMA[5:8]), f"{name}: plain counters nonzero {event}")
    evidence["result"] = "pass"
    print(f"PASS {name}: {json.dumps(event)}")
    return evidence


def main():
    evidence = {"head": "1cb520cff345f06393c45ecc51ac6e44cf433bf3", "model_download": False, "benchmark": False, "cases": {}}
    failures = []
    for name, port, draft in [("plain-1", 19251, False), ("plain-2", 19252, False), ("dflash", 19253, True)]:
        try:
            evidence["cases"][name] = run_request(name, port, draft)
        except Exception as error:
            evidence["cases"][name] = {"result": "fail", "error": str(error)}
            failures.append(f"{name}: {error}")
            print(f"FAIL {name}: {error}")
    if not failures:
        hashes = {name: case["response_sha256"] for name, case in evidence["cases"].items()}
        evidence["output_hashes"] = hashes
        evidence["outputs_match"] = len(set(hashes.values())) == 1
        if not evidence["outputs_match"]:
            failures.append(f"plain/DFlash response hashes differ: {hashes}")
    evidence["result"] = "fail" if failures else "pass"
    evidence["failures"] = failures
    (HERE / "real-offline-evidence.json").write_text(json.dumps(evidence, indent=2, ensure_ascii=False) + "\n")
    require(not failures, "; ".join(failures))


if __name__ == "__main__":
    main()
