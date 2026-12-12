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

## Develop

```sh
task build  # into ./bin
task test
task lint
```
