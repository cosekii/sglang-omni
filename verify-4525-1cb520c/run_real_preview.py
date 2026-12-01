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
CLIENT = Path("/Users/shuohuang/voxt-dev-setup/3043/uiux/shots/verify-4389/behavior/realtime_client")
WAV = Path("/Users/shuohuang/voxt-dev-setup/3043/uiux/shots/verify-4389/synthetic-preview.wav")
SCHEMA = ["event", "window_id", "kind", "audio_sample_count", "append_at_ms", "decision_at_ms", "submit_at_ms", "transcribe_started_at_ms", "transcribe_at_ms", "publish_at_ms", "min_preview_samples", "verify_round_count", "proposed_draft_token_count", "accepted_draft_token_count", "prompt_embeddings_ms", "prefill_ms", "decode_rounds_ms", "chunk_result_ms"]
TIMES = SCHEMA[4:10]


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def run_arm(name, port, draft):
    log_path = HERE / f"real-preview-{name}-server.log"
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
                        if json.load(response).get("status") == "healthy":
                            break
                except Exception:
                    pass
                require(time.monotonic() < deadline, f"{name}: model load timeout")
                time.sleep(0.25)
            client = subprocess.run([str(CLIENT), "-url", f"ws://127.0.0.1:{port}/v1/realtime", "-wav", str(WAV), "-out", str(HERE / f"real-preview-{name}-events.jsonl")], text=True, capture_output=True, timeout=240)
            (HERE / f"real-preview-{name}-client.log").write_text(client.stdout + client.stderr)
            require(client.returncode == 0, f"{name}: client failed: {client.stdout}{client.stderr}")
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
        if value.get("event") == "moss_preview_timing":
            timing.append(value)
    previews = [event for event in timing if event.get("kind") == "preview"]
    finals = [event for event in timing if event.get("kind") == "final"]
    require(len(previews) == 1 and len(finals) == 1 and len(timing) == 2, f"{name}: expected one preview and one final, got {timing}")
    for event in timing:
        require(list(event) == SCHEMA, f"{name}: schema {list(event)}")
        require(event["audio_sample_count"] == 39278, f"{name}: metadata {event}")
        require(event["min_preview_samples"] == 12000, f"{name}: gate {event}")
        require(all(event[TIMES[i]] <= event[TIMES[i + 1]] for i in range(len(TIMES) - 1)), f"{name}: time order {event}")
        require(event["prompt_embeddings_ms"] > 0 and event["prefill_ms"] > 0 and event["decode_rounds_ms"] > 0, f"{name}: missing stages {event}")
        require(type(event["chunk_result_ms"]) in (int, float) and event["chunk_result_ms"] >= 0, f"{name}: result stage {event}")
        if draft:
            require(event["verify_round_count"] > 0 and event["proposed_draft_token_count"] > 0, f"{name}: counters {event}")
        else:
            require(all(event[key] == 0 for key in SCHEMA[11:14]), f"{name}: plain counters {event}")
    event = previews[0]
    sender = [json.loads(line) for line in (HERE / f"real-preview-{name}-events.jsonl").read_text().splitlines()]
    completed = [e for e in sender if e.get("type") == "transcription.completed"]
    require(len(completed) == 1, f"{name}: completion count {len(completed)}")
    output_hash = hashlib.sha256(json.dumps([completed[0].get("text"), completed[0].get("segments")], ensure_ascii=False, sort_keys=True).encode()).hexdigest()
    print(f"PASS preview-{name}: {json.dumps(event)}")
    return {"preview_timing": event, "final_timing": finals[0], "output_sha256": output_hash, "result": "pass"}


def main():
    evidence = {"head": "1cb520cff345f06393c45ecc51ac6e44cf433bf3", "model_download": False}
    evidence["plain"] = run_arm("plain", 19255, False)
    evidence["dflash"] = run_arm("dflash", 19256, True)
    evidence["outputs_match"] = evidence["plain"]["output_sha256"] == evidence["dflash"]["output_sha256"]
    require(evidence["outputs_match"], "plain and DFlash output hashes differ")
    (HERE / "real-preview-evidence.json").write_text(json.dumps(evidence, indent=2, ensure_ascii=False) + "\n")


if __name__ == "__main__":
    main()
