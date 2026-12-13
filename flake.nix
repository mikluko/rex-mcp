{
  description = "MCP server over the Rex control API";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";

  outputs =
    { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;

      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];

      forSystems = f: lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forSystems (pkgs: {
        default = pkgs.callPackage ./nix/package.nix { };
      });

      homeModules.default = import ./nix/home.nix self;

      checks = forSystems (
        pkgs:
        {
          package = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
          version = self.packages.${pkgs.stdenv.hostPlatform.system}.default.tests.version;
        }
        // lib.optionalAttrs pkgs.stdenv.isLinux {
          home = import ./nix/home-check.nix { inherit self pkgs; };
        }
      );

      formatter = forSystems (pkgs: pkgs.nixfmt-tree);
    };
}
