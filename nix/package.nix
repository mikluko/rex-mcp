# go.mod wants go 1.27, newer than nixpkgs 26.05's default go.
{
  lib,
  buildGo127Module,
  testers,
}:
buildGo127Module (finalAttrs: {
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
  ldflags = [
    "-s"
    "-X main.version=${finalAttrs.version}"
  ];

  passthru.tests.version = testers.testVersion { package = finalAttrs.finalPackage; };

  meta = {
    description = "MCP server over the Rex control API";
    homepage = "https://sarak.sh/mikluko/rex-mcp";
    license = lib.licenses.mit;
    mainProgram = "rex-mcp";
  };
})
