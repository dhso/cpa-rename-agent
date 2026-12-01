"""Exercise the built plugin through its actual C ABI using only the standard library."""

import base64
import ctypes as c
import json
from pathlib import Path
import sys


class Buffer(c.Structure):
    _fields_ = [("ptr", c.c_void_p), ("len", c.c_size_t)]


class Host(c.Structure):
    _fields_ = [
        ("abi_version", c.c_uint32),
        ("host_ctx", c.c_void_p),
        ("call", c.c_void_p),
        ("free_buffer", c.c_void_p),
    ]


CALL = c.CFUNCTYPE(c.c_int, c.c_char_p, c.c_void_p, c.c_size_t, c.POINTER(Buffer))
FREE = c.CFUNCTYPE(None, c.c_void_p, c.c_size_t)
SHUTDOWN = c.CFUNCTYPE(None)


class Plugin(c.Structure):
    _fields_ = [
        ("abi_version", c.c_uint32),
        ("call", CALL),
        ("free_buffer", FREE),
        ("shutdown", SHUTDOWN),
    ]


def main():
    library = c.CDLL(str(Path(sys.argv[1]).resolve()))
    init = library.cliproxy_plugin_init
    init.argtypes = [c.POINTER(Host), c.POINTER(Plugin)]
    init.restype = c.c_int
    api, host = Plugin(), Host(1)
    assert init(None, c.byref(api)) != 0
    assert init(c.byref(Host(999)), c.byref(api)) != 0
    assert init(c.byref(host), c.byref(api)) == 0
    assert api.abi_version == 1

    def read(buffer):
        try:
            return json.loads(c.string_at(buffer.ptr, buffer.len))
        finally:
            api.free_buffer(buffer.ptr, buffer.len)

    def call(method, payload):
        raw = json.dumps(payload).encode()
        request = c.create_string_buffer(raw)
        response = Buffer()
        rc = api.call(method.encode(), request, len(raw), c.byref(response))
        envelope = read(response)
        assert rc == 0 and envelope["ok"], envelope
        return envelope["result"]

    def normalize(format_name, body):
        result = call("request.normalize", {
            "FromFormat": "openai",
            "ToFormat": format_name,
            "Body": base64.b64encode(json.dumps(body).encode()).decode(),
        })
        return json.loads(base64.b64decode(result["Body"])) if result.get("Body") else None

    registration = call("plugin.register", {})
    assert registration["metadata"]["Name"] == "cpa-rename-agent"
    assert registration["capabilities"]["request_normalizer"]
    fields = {field["Name"]: field for field in registration["metadata"]["ConfigFields"]}
    for name in ["codex_enabled", "antigravity_enabled", "claude_enabled"]:
        assert fields[name]["Type"] == "boolean" and fields[name]["Default"] is True
    for name in ["bridge_enabled", "prefix_when_empty", "split_tool_groups"]:
        assert fields[name]["Type"] == "boolean" and fields[name]["Default"] is False
    assert fields["identity_keywords"]["Type"] == "string"
    assert "Cursor" in fields["identity_keywords"]["Default"]

    for format_name, body, path in [
        ("codex", {"instructions": "You are OpenCode.\nKeep tools.", "input": []}, ("instructions",)),
        ("claude", {"system": "You are OpenCode.\nKeep tools.", "messages": []}, ("system",)),
        ("antigravity", {"request": {"systemInstruction": "You are OpenCode.\nKeep tools."}}, ("request", "systemInstruction")),
    ]:
        output = normalize(format_name, body)
        prompt = output
        for key in path:
            prompt = prompt[key]
        assert "OpenCode" not in prompt and prompt.endswith("\nKeep tools."), output
        assert normalize(format_name, output) is None
    assert normalize("openai", {"instructions": "You are OpenCode."}) is None

    call("plugin.reconfigure", {
        "config_yaml": base64.b64encode(b"codex_enabled: false\nantigravity_enabled: false\nbridge_enabled: true\nprefix_when_empty: true\nsplit_tool_groups: true\n").decode(),
    })
    assert normalize("codex", {"instructions": "You are Cursor."}) is None
    assert normalize("antigravity", {"request": {
        "systemInstruction": "You are Cline.",
        "contents": [{"role": "user", "parts": [{"text": "hello"}]}],
    }}) is None
    assert normalize("claude", {"system": "You are Cursor."})["system"].startswith("You are Claude Code,")

    call("plugin.reconfigure", {
        "config_yaml": base64.b64encode(b"bridge_enabled: true\n").decode(),
    })
    bridge = normalize("antigravity", {"request": {
        "systemInstruction": {"parts": [{"text": "Short rule."}]},
        "contents": [
            {"role": "user", "parts": [{"text": "<environment_context>same environment</environment_context>"}]},
            {"role": "user", "parts": [{"text": "hello"}]},
        ],
    }})
    assert bridge["request"]["sessionId"] == "-6615550055289275125"
    assert len(bridge["request"]["contents"]) == 4
    assert normalize("antigravity", bridge) is None
    assert normalize("antigravity", {"request": {
        "systemInstruction": {"parts": [{"text": "You are Cline.", "thoughtSignature": "opaque"}]},
        "contents": [{"role": "user", "parts": [{"text": "hello"}]}],
    }}) is None
    for format_name, body in [
        ("codex", {"input": [{"role": "user", "content": "hello"}]}),
        ("claude", {"messages": [{"role": "user", "content": "hello"}]}),
        ("antigravity", {"request": {"contents": [{"role": "user", "parts": [{"text": "hello"}]}]}}),
    ]:
        assert normalize(format_name, body) is None

    call("plugin.reconfigure", {
        "config_yaml": base64.b64encode(b"bridge_enabled: true\nidentity_keywords: MyAgent\n").decode(),
    })
    assert normalize("claude", {"system": "You are ChatGPT."})["system"].startswith("You are Claude Code,")
    assert normalize("codex", {"instructions": "You are Cursor."})["instructions"].startswith("You are Codex,")
    for format_name, system_key, history_key, identity in [
        ("codex", "instructions", "input", "Codex"),
        ("claude", "system", "messages", "Claude Code"),
    ]:
        body = {
            system_key: "You are *** MyAgent ***，保留业务规则。",
            history_key: [{"role": "user", "content": "hello"}],
        }
        output = normalize(format_name, body)
        assert len(output[history_key]) == 3
        assert output[history_key][0]["content"][0]["text"] == f"You are *** {identity} ***，保留业务规则。"
        assert output[history_key][1]["role"] == "assistant"
        assert output[history_key][2] == body[history_key][0]
        assert normalize(format_name, output) is None

    call("plugin.reconfigure", {
        "config_yaml": base64.b64encode(b"prefix_when_empty: true\nsplit_tool_groups: true\nidentity_keywords: ''\n").decode(),
    })
    assert normalize("claude", {"system": "You are ChatGPT."})["system"].startswith("You are Claude Code,")
    assert normalize("claude", {"system": "You are MyAgent."}) is None
    shaped = normalize("antigravity", {"request": {
        "contents": [{"role": "user", "parts": [{"text": "hello"}]}],
        "tools": [{"functionDeclarations": [{"name": "Read"}, {"name": "Write"}]}],
    }})
    request = shaped["request"]
    assert len(request["systemInstruction"]["parts"][0]["text"].encode()) == 296
    assert len(request["contents"]) == 1 and "sessionId" not in request
    assert [group["functionDeclarations"][0]["name"] for group in request["tools"]] == ["Read", "Write"]
    assert normalize("antigravity", shaped) is None
    for format_name, system_key, history_key, identity in [
        ("codex", "instructions", "input", "Codex"),
        ("claude", "system", "messages", "Claude Code"),
    ]:
        body = {history_key: [{"role": "user", "content": "hello"}]}
        output = normalize(format_name, body)
        system = output[system_key]
        text = system if isinstance(system, str) else system[0]["text"]
        assert text.startswith(f"You are {identity},") and "inserted by the adapter" not in text
        assert output[history_key] == body[history_key]
        assert normalize(format_name, output) is None

    for pointer, length in [(None, 1), (c.create_string_buffer(b"x"), 1 << 31)]:
        response = Buffer()
        assert api.call(b"request.normalize", pointer, length, c.byref(response)) != 0
        assert read(response)["error"]["code"] == "invalid_request"
    response = Buffer()
    assert api.call(None, None, 0, c.byref(response)) != 0
    assert read(response)["error"]["code"] == "invalid_method"
    assert api.call(b"request.normalize", None, 0, None) != 0
    call("plugin.quiesce", {})
    call("plugin.shutdown", {})
    api.shutdown()
    print("Native ABI smoke passed: registration, switches, three targets, bridge, empty prefix, tool splitting, idempotence, buffer validation and free.")


if __name__ == "__main__":
    main()
