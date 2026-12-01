#!/usr/bin/env python3
import json
from pathlib import Path
import shlex
import subprocess

V = Path("/private/var/folders/f0/y3512xfn3vn334b7kcc6_hzw0000gn/T/opencode/voxt-verify-4525")
HERE = Path(__file__).resolve().parent
LOG = HERE.parent / "logs-1cb520c"
BUILD = V / "Voxt/build/omni/work/cmake"
NINJA = V / "Voxt/build/omni/work/venv/bin/ninja"
SOURCE = V / "sglang_omni_mlx/native/src/moss/moss_transcriber.cpp"
OLD_SOURCE = LOG / "moss_transcriber-pre-batch-fix.cpp"
OLD_OBJECT = LOG / "moss_transcriber-pre-batch-fix.o"
OLD_TEST = LOG / "moss_offline_final_timing_test-pre-batch-fix"
OBJECT = "CMakeFiles/moss_offline_final_timing_test.dir/src/moss/moss_transcriber.cpp.o"
EMIT = """          EmitOfflineFinalTiming(0, static_cast<int>(row.samples.size()),
                                 row.transcribe_started, result);
"""
source = SOURCE.read_text()
if source.count(EMIT) != 1:
    raise SystemExit("batch timing emitter not found exactly once")
OLD_SOURCE.write_text(source.replace(EMIT, ""))

commands = subprocess.check_output([str(NINJA), "-C", str(BUILD), "-t", "commands", "moss_offline_final_timing_test"], text=True).splitlines()
compile_command = next(c for c in commands if OBJECT in c and " -c " in c)
link_command = next(c for c in commands if OBJECT in c and " -o moss_offline_final_timing_test " in c)

compile_args = shlex.split(compile_command)
for flag, value in [("-o", str(OLD_OBJECT)), ("-MF", str(LOG / "moss_transcriber-pre-batch-fix.d")), ("-MT", str(OLD_OBJECT))]:
    compile_args[compile_args.index(flag) + 1] = value
compile_args[compile_args.index(str(SOURCE))] = str(OLD_SOURCE)
subprocess.run(compile_args, cwd=BUILD, check=True)

link_args = shlex.split(link_command.removeprefix(": && ").removesuffix(" && :"))
link_args[link_args.index(OBJECT)] = str(OLD_OBJECT)
link_args[link_args.index("-o") + 1] = str(OLD_TEST)
subprocess.run(link_args, cwd=BUILD, check=True)

run = subprocess.run([str(OLD_TEST)], text=True, capture_output=True)
log = LOG / "native-revert-test.log"
log.write_text(run.stdout + run.stderr + f"exit_code={run.returncode}\n")
expected = "check failed: one offline timing event per batch row"
passed = run.returncode != 0 and expected in run.stderr
result = {
    "head": "1cb520cff345f06393c45ecc51ac6e44cf433bf3",
    "revert": "removed only the TranscribeBatch EmitOfflineFinalTiming call from the current head",
    "source": str(OLD_SOURCE),
    "test_exit": run.returncode,
    "expected_failure": expected,
    "result": "pass" if passed else "fail",
    "pr_source_modified": False,
}
(LOG / "native-revert-evidence.json").write_text(json.dumps(result, indent=2) + "\n")
print(log.read_text(), end="")
print(json.dumps(result, indent=2))
if not passed:
    raise SystemExit("revert test did not fail for the expected reason")
