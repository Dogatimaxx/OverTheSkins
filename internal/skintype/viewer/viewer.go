// Package viewer serves the embeddable interactive 3D viewer at /3d/{player}.
package viewer

import (
	"net/http"

	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

func init() { skintype.Register(page{}) }

type page struct{}

func (page) Name() string    { return "3d" }
func (page) NeedsSkin() bool { return false }

func (page) Serve(w http.ResponseWriter, _ *http.Request, _ string, _ *skin.Skin) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	// The page reads the player from its own URL, so nothing user-supplied is written into the HTML.
	w.Write([]byte(html))
}

const html = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>OverTheSkins 3D Viewer</title>
<link rel="icon" id="favicon" type="image/png" href="data:,">
<style>
  html, body { margin: 0; height: 100%; overflow: hidden; background: #0f172a; }
  canvas { display: block; cursor: grab; touch-action: none; }
  canvas:active { cursor: grabbing; }
  #status { position: fixed; inset: 0; display: grid; place-items: center; color: #94a3b8; font: 500 0.9rem system-ui, sans-serif; pointer-events: none; }
</style>
</head>
<body>
<canvas id="viewer" aria-label="3D skin viewer. Drag to rotate, scroll to zoom."></canvas>
<div id="status" role="status">Loading skin…</div>
<script src="/skinview3d.bundle.js"></script>
<script>
(async () => {
  const status = document.getElementById("status");
  const params = new URLSearchParams(location.search);
  let username = location.pathname.split("/").filter(Boolean)[1] || "";
  try { username = decodeURIComponent(username); } catch {}
  const encoded = encodeURIComponent(username);
  document.title = username + " · OverTheSkins 3D";
  document.getElementById("favicon").href = "/avatar/" + encoded + "?size=64";

  const bg = params.get("bg") || "";
  if (bg === "transparent") {
    document.documentElement.style.background = document.body.style.background = "transparent";
  } else if (/^[0-9a-f]{6}$/i.test(bg)) {
    document.documentElement.style.background = document.body.style.background = "#" + bg;
  }
  if (typeof skinview3d === "undefined") { status.textContent = "Couldn't load the 3D viewer."; return; }

  let viewer;
  try {
    viewer = new skinview3d.SkinViewer({ canvas: document.getElementById("viewer"), width: innerWidth, height: innerHeight });
  } catch { status.textContent = "The 3D view needs WebGL, which isn't available here."; return; }

  viewer.zoom = 0.8;
  viewer.autoRotate = params.get("rotate") !== "false";
  viewer.autoRotateSpeed = 0.6;
  const animations = {
    walk: skinview3d.WalkingAnimation, run: skinview3d.RunningAnimation, idle: skinview3d.IdleAnimation,
    wave: skinview3d.WaveAnimation, fly: skinview3d.FlyingAnimation, crouch: skinview3d.CrouchAnimation,
  };
  const Animation = animations[params.get("animation") || "walk"];
  viewer.animation = Animation ? new Animation() : null;
  addEventListener("resize", () => viewer.setSize(innerWidth, innerHeight));

  try {
    const priority = params.get("priority");
    const res = await fetch("/skin/" + encoded + (priority ? "?priority=" + encodeURIComponent(priority) : ""));
    if (!res.ok) throw new Error("HTTP " + res.status);
    const model = res.headers.get("X-Skin-Model") === "slim" ? "slim" : "default";
    const url = URL.createObjectURL(await res.blob());
    await viewer.loadSkin(url, { model });
    URL.revokeObjectURL(url);
    status.remove();
    if (params.get("cape") !== "false") {
      try {
        const cres = await fetch("/cape/" + encoded + (priority ? "?priority=" + encodeURIComponent(priority) : ""));
        if (cres.ok) {
          const curl = URL.createObjectURL(await cres.blob());
          await viewer.loadCape(curl);
          URL.revokeObjectURL(curl);
        }
      } catch {}
    }
  } catch { status.textContent = "Skin not found"; }
})();
</script>
</body>
</html>
`
