"""How much of the recorded outputs fastsh sends to the agent, and how many key
facts are left, to compare with `tersa measure bench/manifest.json`.

fastsh runs on Windows only. Build the stand-in program once and copy it with
the name of each tool:

    go build -o bench/bin/replay.exe ./bench/replay
    copy it as npm.exe, go.exe, git.exe, pytest.exe and python3.exe in bench/bin

then:

    python bench/fastsh.py PATH_TO_BENCH COMMAND...
    python bench/fastsh.py C:\\tersa\\bench C:\\tools\\fastsh.exe mcp

PATH_TO_BENCH is the bench folder as Windows sees it. To run it under Wine, use
`wine fastsh.exe mcp` as the command.
"""
import json, os, subprocess, sys, threading

here = os.path.dirname(os.path.abspath(__file__))
bench, command = sys.argv[1], sys.argv[2:]
env = dict(os.environ, REPLAY_CORPUS=bench + "\\corpus")
env["PATH"] = os.path.join(here, "bin") + os.pathsep + env["PATH"]
env["WINEPATH"] = bench + "\\bin"  # only Wine reads it
server = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, env=env)
threading.Timer(100, lambda: (print("no answer in 100 s", flush=True), server.kill(), os._exit(1))).start()


def ask(id, method, params):
    server.stdin.write((json.dumps({"jsonrpc": "2.0", "id": id, "method": method, "params": params}) + "\n").encode())
    server.stdin.flush()
    for line in server.stdout:
        answer = json.loads(line)
        if answer.get("id") == id:
            return answer
    sys.exit("the server closed the connection")


ask(1, "initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "claude-code", "version": "2.1.0"}})
server.stdin.write(b'{"jsonrpc":"2.0","method":"notifications/initialized"}\n')
tools = ask(2, "tools/list", {})["result"]["tools"]
print("Tool definitions sent with every request:", sum(len(json.dumps(t)) for t in tools), "characters\n")
modes = {"as installed": {}, "compact, 8,000 bytes": {"compact": True, "max_output_bytes": 8000}, "compact, 4,000 bytes": {"compact": True, "max_output_bytes": 4000}}
total = {m: [0, 0] for m in modes}
facts, id = 0, 2
print("| Command |", " | ".join(modes), "|\n|---|" + "---:|" * len(modes))
for e in json.load(open(os.path.join(here, "manifest.json"), encoding="utf-8")):
    known = e["cmd"].split()[0] in ("npm", "go", "git", "pytest", "python3")
    row, facts = [], facts + len(e["facts"])
    for mode, options in modes.items():
        id += 1
        r = ask(id, "tools/call", {"name": "run", "arguments": dict(cmd=e["cmd"] if known else "replay " + e["file"], cwd=bench, **options)})
        text = "\n".join(c.get("text", "") for c in r["result"]["content"])
        if "replay: " in text:
            sys.exit(text)
        kept = sum(f in text for f in e["facts"])
        total[mode][0] += len(text)
        total[mode][1] += kept
        row.append(f"{len(text)} ({kept}/{len(e['facts'])})")
    print("|", e["desc"], "|", " | ".join(row), "|", flush=True)
print("| **Total** |", " | ".join(f"**{chars}** ({kept}/{facts})" for chars, kept in total.values()), "|", flush=True)
server.kill()
os._exit(0)
