# go.mod wants go 1.27, newer than nixpkgs 26.05's default go.
{ lib, buildGo127Module }:
buildGo127Module {
  pname = "rex-mcp";
  version = lib.fileContents ../VERSION;

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../cmd
      ../internal
    ];
  };

  vendorHash = "sha256-nxE2G+EJdAtMaEOQCNPxn0eetmOpcxKkpEV0SG97QjU=";
  env.CGO_ENABLED = "0";
  ldflags = [ "-s" ];

  meta = {
    description = "MCP server over the Rex control API";
    homepage = "https://sarak.sh/mikluko/rex-mcp";
    mainProgram = "rex-mcp";
  };
}
