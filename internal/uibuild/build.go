package uibuild

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"validex/internal/appidentity"
)

type Options struct {
	FrontendDir string
	OutputDir   string
	Development bool
}

type Result struct {
	OutputDir string
	JSBytes   int
	CSSBytes  int
}

// bridgeShimJS exposes window.canbridge.Bridge over Wails v3's in-memory asset
// handler (zero open TCP ports). When an E2E fixture pre-injects window.canbridge,
// this shim leaves it untouched.
const bridgeShimJS = `(function(){
if(window.canbridge&&window.canbridge.Bridge)return;
const methods=[
"Bootstrap","LoadCollectionLibrary","SaveCollectionLibrary",
"ImportCollectionFile","ExportCollectionFile","SendRequest","CancelRequest",
"ImportOpenAPI","ValidateOpenAPIResponse","GetMockServer","UpdateMockRoutes",
"StartMockServer","StopMockServer","ClearMockHits","ImportMockOpenAPI",
"RunSSE","CancelToolOperation","InspectMCP","CallMCP",
"GetWebhookCatcher","StartWebhookCatcher","StopWebhookCatcher",
"ClearWebhookEvents","SendSampleWebhook","VerifyWebhookHMAC","ReplayWebhook",
"VerifyJWT","ComputeCrypto","BuildSafeAIBundle","RunCollection","AnalyzeNetwork",
"StartPerformanceRun","GetPerformanceSnapshot","StopPerformanceRun",
"GetPerformanceReport","LintOpenAPI","CheckForUpdates","InstallUpdate",
"GetDataDirectory","ChooseDataDirectory","OpenDataDirectory",
"LoadWorkspaceFiles","SaveWorkspaceFiles"
];
async function invoke(method,args){
const res=await fetch("/__validex__/invoke",{
method:"POST",
headers:{"Content-Type":"application/json","X-Validex-Request":"1"},
body:JSON.stringify({method,args})
});
const payload=await res.json().catch(()=>({}));
if(!res.ok||payload.error){
throw new Error(typeof payload.error==="string"&&payload.error?payload.error:"Validex backend call failed");
}
return payload.result;
}
const Bridge={};
for(const name of methods){
Bridge[name]=(...args)=>invoke(name,args);
}
Bridge.WriteClipboardText=async(value)=>{
const res=await fetch("/__validex__/clipboard",{
method:"POST",
headers:{"Content-Type":"application/json","X-Validex-Request":"1"},
body:JSON.stringify({text:String(value??"")})
});
if(!res.ok)return false;
const payload=await res.json().catch(()=>({}));
return Boolean(payload.ok);
};
Object.freeze(Bridge);
Object.defineProperty(window,"canbridge",{
value:Object.freeze({Bridge}),
configurable:false,
writable:false
});
})();
`

func BuildFrontend(opts Options) (Result, error) {
	frontendDir, err := filepath.Abs(opts.FrontendDir)
	if err != nil {
		return Result{}, fmt.Errorf("resolve frontend dir: %w", err)
	}
	outputDir := opts.OutputDir
	if strings.TrimSpace(outputDir) == "" {
		outputDir = filepath.Join(frontendDir, "dist")
	}
	outputDir, err = filepath.Abs(outputDir)
	if err != nil {
		return Result{}, fmt.Errorf("resolve output dir: %w", err)
	}

	entryTS := filepath.Join(frontendDir, "src", "main.ts")
	stylesCSS := filepath.Join(frontendDir, "src", "styles.css")
	publicDir := filepath.Join(frontendDir, "public")

	jsResult := api.Build(api.BuildOptions{
		EntryPoints: []string{entryTS},
		Bundle:      true,
		Format:      api.FormatESModule,
		Platform:    api.PlatformBrowser,
		Target:      api.ES2022,
		Define: map[string]string{
			"__VALIDEX_VERSION__": strconv.Quote(appidentity.CurrentVersion()),
		},
		MinifyWhitespace:  !opts.Development,
		MinifyIdentifiers: !opts.Development,
		MinifySyntax:      !opts.Development,
		LegalComments:     api.LegalCommentsNone,
		Sourcemap:         sourcemapMode(opts.Development),
		Write:             false,
		Outfile:           "app.js",
	})
	if len(jsResult.Errors) > 0 {
		return Result{}, fmt.Errorf("esbuild TypeScript failed: %s", formatMessages(jsResult.Errors))
	}

	cssResult := api.Build(api.BuildOptions{
		EntryPoints:      []string{stylesCSS},
		Bundle:           true,
		MinifyWhitespace: !opts.Development,
		MinifySyntax:     !opts.Development,
		LegalComments:    api.LegalCommentsNone,
		Write:            false,
		Outfile:          "styles.css",
	})
	if len(cssResult.Errors) > 0 {
		return Result{}, fmt.Errorf("esbuild CSS failed: %s", formatMessages(cssResult.Errors))
	}

	if err := cleanDistPreservingGitkeep(outputDir); err != nil {
		return Result{}, err
	}
	assetsDir := filepath.Join(outputDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("create assets dir: %w", err)
	}

	var jsBytes, cssBytes int
	for _, out := range jsResult.OutputFiles {
		name := filepath.Base(out.Path)
		if err := os.WriteFile(filepath.Join(assetsDir, name), out.Contents, 0o644); err != nil {
			return Result{}, fmt.Errorf("write %s: %w", name, err)
		}
		if name == "app.js" {
			jsBytes = len(out.Contents)
		}
	}
	for _, out := range cssResult.OutputFiles {
		name := filepath.Base(out.Path)
		if err := os.WriteFile(filepath.Join(assetsDir, name), out.Contents, 0o644); err != nil {
			return Result{}, fmt.Errorf("write %s: %w", name, err)
		}
		if name == "styles.css" {
			cssBytes = len(out.Contents)
		}
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "bridge.js"), []byte(bridgeShimJS), 0o644); err != nil {
		return Result{}, fmt.Errorf("write bridge.js: %w", err)
	}

	if err := copyPublicFiles(publicDir, outputDir); err != nil {
		return Result{}, err
	}

	indexHTML := buildIndexHTML(opts.Development)
	if err := os.WriteFile(filepath.Join(outputDir, "index.html"), []byte(indexHTML), 0o644); err != nil {
		return Result{}, fmt.Errorf("write index.html: %w", err)
	}

	return Result{
		OutputDir: outputDir,
		JSBytes:   jsBytes,
		CSSBytes:  cssBytes,
	}, nil
}

func sourcemapMode(dev bool) api.SourceMap {
	if dev {
		return api.SourceMapLinked
	}
	return api.SourceMapNone
}

func formatMessages(msgs []api.Message) string {
	parts := make([]string, 0, len(msgs))
	for _, msg := range msgs {
		if msg.Location != nil {
			parts = append(parts, fmt.Sprintf("%s:%d:%d: %s", msg.Location.File, msg.Location.Line, msg.Location.Column, msg.Text))
		} else {
			parts = append(parts, msg.Text)
		}
	}
	return strings.Join(parts, "; ")
}

func cleanDistPreservingGitkeep(outputDir string) error {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("prepare output dir: %w", err)
	}
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		return fmt.Errorf("read output dir: %w", err)
	}
	for _, entry := range entries {
		if entry.Name() == ".gitkeep" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(outputDir, entry.Name())); err != nil {
			return fmt.Errorf("clean %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func copyPublicFiles(publicDir, outputDir string) error {
	entries, err := os.ReadDir(publicDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read public dir: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == ".gitkeep" || entry.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(publicDir, name), filepath.Join(outputDir, name), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(dst), err)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("copy %s -> %s: %w", src, dst, err)
	}
	return out.Close()
}

func buildIndexHTML(dev bool) string {
	devMarker := ""
	if dev {
		devMarker = "\n    <script>window.__VALIDEX_DEV__ = true;</script>"
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <meta name="color-scheme" content="light dark" />
    <link rel="icon" type="image/svg+xml" href="./appicon.svg" />
    <link rel="icon" type="image/png" href="./appicon.png" />
    <link rel="stylesheet" href="./assets/styles.css" />
    <title>Validex</title>
  </head>
  <body>
    <div id="root"></div>%s
    <script src="./assets/bridge.js"></script>
    <script type="module" src="./assets/app.js"></script>
  </body>
</html>
`, devMarker)
}
