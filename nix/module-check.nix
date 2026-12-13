# The module evaluates, and its unit passes every allowed subject.
{
  self,
  nixpkgs,
  pkgs,
}:
let
  inherit (pkgs.stdenv.hostPlatform) system;
  host = nixpkgs.lib.nixosSystem {
    inherit system;
    modules = [
      self.nixosModules.default
      {
        boot.isContainer = true;
        system.stateVersion = "26.05";
        services.rex-mcp = {
          enable = true;
          user = "nobody";
          server = "unix:///run/user/1000/rex/server.sock";
          access = "read-only";
          resource = "https://rex.example.com";
          issuer = "https://id.example.com";
          allowSubjects = [
            "alice"
            "bob"
          ];
        };
      }
    ];
  };
  unit = host.config.systemd.units."rex-mcp.service".unit;
in
pkgs.runCommand "rex-mcp-module-check" { } ''
  grep -F -- '"-allow-subject=alice" "-allow-subject=bob"' ${unit}/rex-mcp.service
  touch $out
''
