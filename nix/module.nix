# services.rex-mcp: the server over HTTP, as the user whose Rex server it
# drives. Whoever it lets in has that user's shell under any access level but
# read-only, so the unit is not sandboxed from that user's files.
self:
{
  config,
  lib,
  pkgs,
  utils,
  ...
}:
let
  cfg = config.services.rex-mcp;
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
    user = lib.mkOption {
      type = lib.types.str;
      example = "alice";
      description = "The user whose Rex server to drive. Rex admits its own user over the socket.";
    };
    server = lib.mkOption {
      type = lib.types.str;
      example = "unix:///run/user/1000/rex/server.sock";
      description = "The address of the Rex server.";
    };
    access = lib.mkOption {
      type = lib.types.enum [
        "read-only"
        "drive"
        "admin"
      ];
      description = "What the tools may do. Anything above read-only amounts to a shell as the user.";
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
    systemd.services.rex-mcp = {
      description = "Rex MCP server";
      wantedBy = [ "multi-user.target" ];
      wants = [ "network-online.target" ];
      after = [ "network-online.target" ];
      # It exits while the Rex server or the issuer is out of reach, which at
      # boot may outlast systemd's default start limit.
      startLimitIntervalSec = 0;
      serviceConfig = {
        ExecStart = utils.escapeSystemdExecArgs (
          [
            (lib.getExe cfg.package)
            "-server=${cfg.server}"
            "-access=${cfg.access}"
            "-listen=${cfg.listen}"
            "-resource=${cfg.resource}"
            "-issuer=${cfg.issuer}"
          ]
          ++ map (sub: "-allow-subject=${sub}") cfg.allowSubjects
        );
        User = cfg.user;
        Restart = "always";
        RestartSec = 5;
        CapabilityBoundingSet = "";
        NoNewPrivileges = true;
        PrivateTmp = true;
        ProtectSystem = "strict";
        ProtectHome = "read-only";
      };
    };
  };
}
