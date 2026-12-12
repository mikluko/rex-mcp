package server

// Access is how much of the Rex server the tools reach.
type Access int

const (
	// ReadOnly offers the methods known to change nothing. A method the server
	// adds later stays hidden until this package knows it.
	ReadOnly Access = iota
	// Drive adds everything that works on sessions and what they hold,
	// methods the server adds later included. It can type into a shell, so it
	// can do whatever the server's account can.
	Drive
	// Admin adds the methods that reconfigure or stop the server.
	Admin
)

// plumbing names the methods with no use to an MCP client: they serve the
// connection that calls them, or hand out a ticket for a data stream. The
// generic block.method would also call a block method another rule hides.
var plumbing = set(
	"block.method",
	"client.reply",
	"client.set_label",
	"client.set_script",
	"com.superlogical.terminal.download_begin",
	"com.superlogical.terminal.upload_begin",
	"data.connect",
	"help.all",
	"session.attach",
	"session.attach_all",
	"session.bootstrap",
	"session.detach",
	"session.disown_block",
	"session.help",
	"session.own_block",
)

// hostList names the methods that change which servers every client of the
// account connects to. The catalog does not mark them local.
var hostList = set("hosts.put", "hosts.remove")

var readOnly = set(
	"block_creator.list",
	"client.inspect",
	"client.keymap",
	"client.list",
	"com.superlogical.onboarding.state",
	"com.superlogical.terminal.blob_read",
	"com.superlogical.terminal.clipboard_read",
	"com.superlogical.terminal.format",
	"com.superlogical.terminal.input_mode",
	"com.superlogical.terminal.list_dir",
	"com.superlogical.terminal.modes",
	"com.superlogical.terminal.ports",
	"com.superlogical.terminal.process",
	"com.superlogical.terminal.program_status",
	"com.superlogical.terminal.pwd",
	"com.superlogical.terminal.size",
	"com.superlogical.terminal.title",
	"com.superlogical.tunnel.info",
	"hosts.list",
	"server.apple.privacy_status",
	"server.status",
	"server.version",
	"server.whoami",
	"session.describe_block",
	"session.list",
	"session.list_blocks",
	"session.list_clients",
	"session.view",
	"target.complete",
	"target.resolve",
)

func (a Access) allows(method string, local bool) bool {
	switch {
	case plumbing[method]:
		return false
	case readOnly[method]:
		return true
	case local || hostList[method]:
		return a >= Admin
	}
	return a >= Drive
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
