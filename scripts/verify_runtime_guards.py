"""Exercise R5 live-runtime controls and real bypass plants in scratch only."""

from pathlib import Path
import json
import re
import shutil
import tempfile

from gate_common import report, run


def empty_round_contract(root: Path, base: Path) -> int:
    """Exercise load-shedding through real public operations in scratch only."""
    scratch = base / "empty-rounds"
    scratch.mkdir()
    snapshot(root, scratch)
    harness = scratch / "internal/contracttest/consumer_test.go"
    body = harness.read_text()
    anchor = '"internal/contracttest/testdata/runtime_test.go.txt": "runtime_test.go"'
    if body.count(anchor) != 1:
        return report("runtime.empty-rounds", ["consumer fixture map anchor changed"])
    extra = ', "internal/contracttest/testdata/empty_rounds_test.go.txt": "empty_rounds_test.go"'
    harness.write_text(body.replace(anchor, anchor + extra, 1))
    command = ["go", "test", "-vet=off", "-count=1", "-v", "-run", "^TestPublicConsumer$", "./internal/contracttest"]
    result = run(command, scratch)
    output = result.stdout + result.stderr
    good = result.returncode == 0 and "--- PASS: TestG23EmptyRounds" in output
    failures = report("runtime.empty-rounds", [] if good else [output], "three empty rounds bounded through tools, prompts and resources")
    if not good:
        return failures + report("runtime.empty-round-limit", ["positive control failed; plant not qualified"])
    path = scratch / "mcp/fulfillment.go"
    body = path.read_text()
    anchor = "if empty >= 3 || attempt == 9 {"
    if body.count(anchor) != 1:
        return failures + report("runtime.empty-round-limit", ["empty-round bound anchor changed"])
    path.write_text(body.replace(anchor, "if empty >= 300 || attempt == 9 {", 1))
    result = run(command, scratch)
    output = result.stdout + result.stderr
    caught = result.returncode != 0 and "FAIL empty-round bound calls=" in output and "[build failed]" not in output
    return failures + report("runtime.empty-round-limit", [] if caught else [output], "compilable load-shedding retry bypass caught")


def remove_feature_dtos(scratch: Path) -> set[str]:
    """Remove generated feature message declarations in a scratch design proof.

    The generator emits one unindented type/function per declaration, with
    contiguous line documentation. Fail closed if that layout changes. This
    never runs on the live output and does not simulate a qualified schema pin.
    """
    path = scratch / "protocol/owned.go"
    body = path.read_text()
    starts = [match.start() for match in re.finditer(r"(?m)^(?://[^\n]*\n)*(?:type|func)\s", body)]
    if not starts or re.search(r"(?m)^(?:var|const)\s", body):
        raise ValueError("generated declaration layout changed")
    declarations = [body[start:end] for start, end in zip(starts, starts[1:] + [len(body)])]
    cores = [re.sub(r"(?m)//[^\n]*", "", declaration) for declaration in declarations]
    types = [re.match(r"\s*type\s+(\w+)", core) for core in cores]
    names = {match[1] for match in types if match}
    removed = {name for name in names if name == "Root" or name.startswith(("CreateMessage", "ListRoots", "Sampling"))}
    required = {"Root", "CreateMessageRequestParams", "CreateMessageResult", "ListRootsResult"}
    if not required <= removed:
        raise ValueError("feature DTO removal control is incomplete")
    identifiers = [set(re.findall(r"\b[A-Za-z_]\w*\b", core)) for core in cores]
    while True:
        expanded = removed | {match[1] for match, used in zip(types, identifiers) if match and used & removed}
        if expanded == removed:
            break
        removed = expanded
    kept = body[:starts[0]] + "".join(declaration for declaration, used in zip(declarations, identifiers) if not used & removed)
    if any(re.search(r"(?m)^type " + re.escape(name) + r"\b", kept) for name in removed):
        raise ValueError("removed feature declaration survived")
    if not {"InputRequest", "InputResponse"} <= names - removed:
        raise ValueError("stable input envelopes were removed")
    path.write_text(kept)
    private = scratch / "mcp/middleware_bridge.go"
    source = private.read_text()
    anchor = '\tcase "sampling/createMessage":\n\t\treturn ownedMiddlewareRequest[p.CreateMessageRequestParams](source)\n\tcase "roots/list":\n\t\treturn ownedMiddlewareRequest[p.ListRootsRequestFieldsParams](source)\n'
    if source.count(anchor) != 1:
        raise ValueError("private feature projection anchor changed")
    private.write_text(source.replace(anchor, "", 1))
    return removed


def removal_contract(root: Path, base: Path) -> int:
    scratch = base / "bridge-removal"
    scratch.mkdir()
    snapshot(root, scratch)
    # Replace only private fulfillment in this scratch design proof. The live
    # source must still pass every real callback scenario above.
    stub = '''package mcp
import("context";sdk "github.com/modelcontextprotocol/go-sdk/mcp")
func clientCapabilities(ClientOptions) map[string]any{return map[string]any{}}
func(s *ClientSession)callToolRounds(context.Context,*sdk.CallToolParams)(*sdk.CallToolResult,error){return nil,typed(ErrProtocol,"removed",nil)}
func(s *ClientSession)getPromptRounds(context.Context,*sdk.GetPromptParams)(*sdk.GetPromptResult,error){return nil,typed(ErrProtocol,"removed",nil)}
func(s *ClientSession)readResourceRounds(context.Context,*sdk.ReadResourceParams)(*sdk.ReadResourceResult,error){return nil,typed(ErrProtocol,"removed",nil)}
'''
    (scratch / "mcp/fulfillment.go").write_text(stub)
    try:
        removed = remove_feature_dtos(scratch)
    except ValueError as error:
        return report("runtime.bridge-removal-signatures", [str(error)])
    consumer = base / "removal-consumer"
    consumer.mkdir()
    module = "github.com/maccavelli/go-mcp-lib"
    mod = (root / "go.mod").read_text().replace("module " + module, "module example.invalid/removal", 1)
    mod += "\nrequire " + module + " v0.0.0\nreplace " + module + " => " + json.dumps(scratch.as_posix()) + "\n"
    (consumer / "go.mod").write_text(mod)
    shutil.copy2(root / "go.sum", consumer / "go.sum")
    shutil.copy2(root / "internal/contracttest/testdata/signatures_test.go.txt", consumer / "consumer_test.go")
    command = ["go", "test", "-vet=off", "-run", "^$", "."]
    result = run(command, consumer)
    failures = report("runtime.bridge-removal-signatures", [] if result.returncode == 0 else [result.stdout + result.stderr],
                      f"stable consumer compiled with {len(removed)} generated feature DTOs and dependent helpers removed")
    path = scratch / "mcp/client.go"
    body = path.read_text()
    anchor = "type InputHandler func(context.Context, *mcplib.InputRequest) (*mcplib.InputResponse, error)"
    if body.count(anchor) != 1:
        return failures + report("runtime.signature-control", ["signature anchor changed"])
    path.write_text(body.replace(anchor, "type InputHandler func(context.Context, *mcplib.ListRootsResult) (*mcplib.InputResponse, error)", 1))
    result = run(command, consumer)
    output = result.stdout + result.stderr
    caught = result.returncode != 0 and "undefined: mcplib.ListRootsResult" in output
    failures += report("runtime.feature-signature-control", [] if caught else [output], "compiler rejected dependency on deleted roots DTO")
    path.write_text(body.replace(anchor, "type InputHandler func(context.Context) (*mcplib.InputResponse, error)", 1))
    result = run(command, consumer)
    output = result.stdout + result.stderr
    caught = result.returncode != 0 and "consumer_test.go:" in output and "cannot use" in output
    return failures + report("runtime.signature-control", [] if caught else [output], "compiler rejected changed public callback signature")


def snapshot(root: Path, target: Path) -> None:
    for name in ("go.mod", "go.sum"):
        shutil.copy2(root / name, target / name)
    for name in ("codec", "protocol", "mcp", "internal", "transport"):
        shutil.copytree(root / name, target / name)


def main() -> int:
    root = Path(__file__).resolve().parent.parent
    command = ["go", "test", "-vet=off", "-count=1", "-run",
               "^(TestPublicConsumer|TestInputCodecDiscriminators|TestInputRequiredRootsAdapter|TestInternalTransportOwnership|TestForeignResponseCacheDisabled|TestOwnedPublicAPI)$",
               "./internal/contracttest", "./internal/transporthandle", "./mcp", "./mcp/internal/sdkbridge"]
    cases = (
        ("authorization", "mcp/middleware.go", "if c.auth != nil {", "if false && c.auth != nil {", "FAIL live layer counts"),
        ("admission", "mcp/middleware.go", "if c.admit != nil {", "if false && c.admit != nil {", "FAIL live layer counts"),
        ("output", "mcp/middleware.go", "if c.validate != nil {", "if false && c.validate != nil {", "FAIL live enforcement"),
        ("double-user", "mcp/middleware.go", "s.userChain = append(s.userChain, m...)", "s.userChain = append(s.userChain, m...)\n\ts.userChain = append(s.userChain, m...)", "FAIL live layer counts"),
        ("automatic-fulfillment", "mcp/client.go", "Disabled: true", "Disabled: false", "FAIL owned fulfillment"),
        ("server-snapshot", "mcp/server.go", "owned.Implementation = impl", "owned.Implementation = opts.Implementation", "FAIL mutable server options"),
        ("defaults", "mcp/schema.go", "if d == nil {", "if true || d == nil {", "FAIL exact default rounded"),
        ("cancellation-kind", "mcp/errors.go", 'return typed(ErrCancelled, "operation cancelled", ctx.Err())', 'return typed(ErrToolCall, "operation cancelled", ctx.Err())', "FAIL cancellation boundary not exercised"),
        ("cancellation-cause", "mcp/errors.go", 'return typed(ErrCancelled, "operation cancelled", ctx.Err())', 'return typed(ErrCancelled, "operation cancelled", nil)', "FAIL cancellation boundary not exercised"),
        ("blind-retry", "mcp/fulfillment.go", 'responses, err = s.fulfill(ctx, requests)\n\t\tif err != nil {\n\t\t\treturn nil, err\n\t\t}', 'responses, err = s.fulfill(ctx, requests)\n\t\tif err != nil {\n\t\t\tcontinue\n\t\t}', "FAIL terminal failure blindly reissued side effects"),
        ("input-response-method", "mcp/fulfillment.go", "if err := validate(response); err != nil {", "if err := validate(response); false && err != nil {", "FAIL invalid callback response not exercised"),
        ("completion-identity", "mcp/dispatch.go", 'return "completion:" + string(body)', 'return "completion:" + string(body[:0])', "FAIL completion authorization identity"),
        ("subscription-identity", "mcp/dispatch.go", 'return "subscription:" + string(body)', 'return "subscription:" + string(body[:0])', "FAIL subscription authorization identity"),
        ("private-cause", "mcp/errors.go", 'publicMessage(e.Msg))', 'publicMessage(e.Msg)) + fmt.Sprint(e.Cause)', "FAIL private cause leaked"),
        ("sdk-extraction", "mcp/server.go", "type registration struct {", "func (s *Server) UnwrapSDK() *sdk.Server { return s.sdk }\n\ntype registration struct {", "FAIL SDK runtime escaped"),
        ("optional-roots", "mcp/internal/sdkbridge/input.go", 'request["params"] = map[string]any{}', '_ = request // deliberately omit the SDK-only adaptation', "FAIL valid omitted roots params rejected"),
        ("foreign-cache", "mcp/client.go", 'client.sdk.AddSendingMiddleware(withoutResponseCache)', '// deliberately enable SDK response caching', "FAIL foreign response cache"),
        ("transport-reuse", "internal/transporthandle/handle.go", ' || handle.state.used.Swap(true)', '', "FAIL copied handle reused a consumed transport"),
    )
    failures = 0
    with tempfile.TemporaryDirectory(prefix="mcp-runtime-guards-") as temporary:
        base = Path(temporary)
        control = base / "control"
        control.mkdir()
        snapshot(root, control)
        result = run(command, control)
        good = result.returncode == 0
        failures += report("runtime.control", [] if good else [result.stdout + result.stderr])
        for name, filename, anchor, replacement, diagnostic in cases:
            if not good:
                failures += report("runtime." + name, ["positive control failed; plant not qualified"])
                continue
            scratch = base / name
            scratch.mkdir()
            snapshot(root, scratch)
            path = scratch / filename
            body = path.read_text()
            if body.count(anchor) != 1:
                failures += report("runtime." + name, ["plant anchor changed"])
                continue
            path.write_text(body.replace(anchor, replacement, 1))
            result = run(command, scratch)
            output = result.stdout + result.stderr
            caught = result.returncode != 0 and diagnostic in output and "[build failed]" not in output
            failures += report("runtime." + name, [] if caught else [output],
                               "compilable bypass caught: " + diagnostic)
        if good:
            failures += empty_round_contract(root, base)
            failures += removal_contract(root, base)
        else:
            failures += report("runtime.empty-rounds", ["positive control failed; boundary not qualified"])
            failures += report("runtime.bridge-removal-signatures", ["positive control failed; design proof not qualified"])
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
