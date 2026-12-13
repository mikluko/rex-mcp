# services.rex-mcp: the server over HTTP, a systemd user service beside the
# Rex server it drives. Anything above read-only amounts to a shell as this
# user for whoever it lets in.
self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.rex-mcp;
  args = [
    "-access=${cfg.access}"
    "-listen=${cfg.listen}"
    "-resource=${cfg.resource}"
    "-issuer=${cfg.issuer}"
  ]
  ++ map (sub: "-allow-subject=${sub}") cfg.allowSubjects;
in
{
  options.services.rex-mcp = {
    enable = lib.mkEnableOption "the Rex MCP server over HTTP";
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "rex-mcp.packages.\${system}.default";
      description = "The rex-mcp package.";
    };
    server = lib.mkOption {
      type = lib.types.str;
      default = "unix://%t/rex/server.sock";
      description = "The address of the Rex server. systemd expands its specifiers; the default is this user's own server.";
    };
    access = lib.mkOption {
      type = lib.types.enum [
        "read-only"
        "drive"
        "admin"
      ];
      description = "What the tools may do. Anything above read-only amounts to a shell as this user.";
    };
    listen = lib.mkOption {
      type = lib.types.str;
      default = "127.0.0.1:8080";
      description = "The address the HTTP server listens on.";
    };
    resource = lib.mkOption {
      type = lib.types.str;
      example = "https://rex.example.com";
      description = "The URL clients connect to, which their tokens name as audience.";
    };
    issuer = lib.mkOption {
      type = lib.types.str;
      example = "https://id.example.com";
      description = "The OpenID Connect provider that issues the tokens.";
    };
    allowSubjects = lib.mkOption {
      type = lib.types.nonEmptyListOf lib.types.str;
      description = "The sub claims of the users to let in.";
    };
  };

  config = lib.mkIf cfg.enable {
    systemd.user.services.rex-mcp = {
      Unit = {
        Description = "Rex MCP server";
        After = [ "rex.socket" ];
        # It exits while the Rex server or the issuer is out of reach, which
        # at boot may outlast systemd's default start limit.
        StartLimitIntervalSec = 0;
      };
      Service = {
        Environment = [ "REX_SERVER=${cfg.server}" ];
        ExecStart = "${pkgs.writeShellScript "rex-mcp" ''
          exec ${lib.escapeShellArgs ([ (lib.getExe cfg.package) ] ++ args)}
        ''}";
        Restart = "always";
        RestartSec = 5;
      };
      Install.WantedBy = [ "default.target" ];
    };
  };
}
