# rex-mcp

An MCP server that lets an MCP client drive [Rex](https://www.superlogical.com/rex/docs): list and create
sessions, arrange windows and blocks, type into terminals and read their output.

The tools come from the description the Rex server publishes of its own API, so they match the Rex version you run.

## Install

```sh
go install sarak.sh/mikluko/rex-mcp/cmd/rex-mcp@latest
claude mcp add rex -- rex-mcp
```

The second command registers it with Claude Code. Any MCP client that starts a local process works the same way: the
command is `rex-mcp`, with no arguments.

## Choose a Rex server

Without `-server`, rex-mcp asks the `rex` CLI for this machine's server, and the CLI starts one if none is running.
To name another server, pass its address in `-server` or `REX_SERVER`:

```sh
rex-mcp -server unix:///run/user/1000/rex/server.sock
rex-mcp -server https://box.example.ts.net
```

Host labels and `ssh://` addresses, which the `rex` CLI accepts, are not supported. rex-mcp sends no credentials: the
Rex server identifies the caller by its Unix user or its Tailscale identity.

## Limit what the tools do

| `-access`         | Tools                                                                                 |
|-------------------|---------------------------------------------------------------------------------------|
| `read-only`       | list and inspect sessions, read terminals                                             |
| `drive` (default) | also create, arrange, type into and close sessions, windows and blocks                |
| `admin`           | also stop and reconfigure the Rex server, its Tailscale and its list of hosts         |

`drive` is not a sandbox. A client that can type into a shell can do anything the Rex server's account can. Even
`read-only` shows everything on the screens of every session, and what programs there copied to the clipboard.

A method that a newer Rex adds appears by itself under `drive`, or under `admin` when Rex accepts it only over its
local socket. Under `read-only` it stays hidden until rex-mcp knows it.

## Serve remote clients over HTTP

With `-listen`, rex-mcp serves MCP over HTTP, and an OpenID Connect provider decides who the caller is:

```sh
rex-mcp -listen 127.0.0.1:8080 \
  -resource https://rex.example.com/mcp \
  -issuer https://id.example.com \
  -allow-subject 6f1c0a52-0000-4000-8000-000000000000
```

- `-resource` is the public URL clients connect to. rex-mcp speaks plain HTTP, so put a reverse proxy with TLS in front
  of it that passes that path and `/.well-known/oauth-protected-resource/mcp`, the same path under the well-known prefix.
- `-issuer` must issue access tokens that are JWTs and carry the resource URL in `aud`. Clients register with the issuer,
  not with rex-mcp.
- `-allow-subject` is the `sub` of a user to let in, and can be repeated. Everyone else the issuer knows gets a 403, and
  their `sub` is logged.

Everyone let in shares one Rex server and one `-access` level.

rex-mcp checks the user and the audience of a token, not the client that brought it: any client the issuer lets request
this resource for an allowed user gets the same access. Disabling a user at the issuer takes effect when their access
token expires; to cut them off at once, restart rex-mcp without their `-allow-subject`.

### With home-manager

On Linux, the flake's `homeModules.default` runs this as a systemd user service beside your own Rex server:

```nix
services.rex-mcp = {
  enable = true;
  access = "drive";
  resource = "https://rex.example.com/mcp";
  issuer = "https://id.example.com";
  allowSubjects = [ "6f1c0a52-0000-4000-8000-000000000000" ];
};
```

The service stops when you log out unless your account lingers: `loginctl enable-linger`.

## Develop

```sh
task build  # into ./bin
task test
task lint
```

## License

MIT. See [LICENSE](LICENSE).
