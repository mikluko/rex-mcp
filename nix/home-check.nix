# The service of the module, evaluated against a stand-in for home-manager's
# option, hands the program every allowed subject intact.
{ self, pkgs }:
let
  inherit (pkgs) lib;
  home = lib.evalModules {
    specialArgs = { inherit pkgs; };
    modules = [
      self.homeModules.default
      {
        options.systemd.user.services = lib.mkOption { type = lib.types.attrsOf lib.types.anything; };
        config.services.rex-mcp = {
          enable = true;
          package = pkgs.writeShellScriptBin "rex-mcp" ''printf "%s\n" "$@"'';
          access = "read-only";
          resource = "https://rex.example.com";
          issuer = "https://id.example.com";
          allowSubjects = [
            "alice"
            "b%o$b"
          ];
        };
      }
    ];
  };
  service = home.config.systemd.user.services.rex-mcp.Service;
in
assert service.Environment == [ "REX_SERVER=unix://%t/rex/server.sock" ];
pkgs.runCommand "rex-mcp-home-check" { } ''
  ${service.ExecStart} | grep -Fx -- '-allow-subject=alice'
  ${service.ExecStart} | grep -Fx -- '-allow-subject=b%o$b'
  touch $out
''
