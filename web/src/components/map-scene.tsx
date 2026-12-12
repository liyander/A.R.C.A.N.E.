"use client";

import * as React from "react";
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { Button } from "@/components/ui/button";

export type MapNode = {
  id: string;
  label: string;
  type: string;
  detail?: string;
  size?: number;
  lines?: number;
  routes?: number;
};
export type MapLink = { from: string; to: string; relation: string };

const infraColors: Record<string, string> = {
  root_domain: "#b46b51", subdomain: "#bc8a5d", ip: "#4b9da8",
  app: "#8a77b3", service: "#bc914b", endpoint: "#65a884",
};
const sourceColors: Record<string, string> = {
  code: "#4b9da8", route: "#c08b48", config: "#77a686", docs: "#9a83b2", other: "#8b9189",
};

function palette(type: string, variant: "infra" | "source") {
  return variant === "infra" ? infraColors[type] ?? "#899185" : sourceColors[type] ?? sourceColors.other;
}

function labelSprite(text: string, color: string, dark: boolean) {
  const canvas = document.createElement("canvas");
  canvas.width = 512;
  canvas.height = 96;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  ctx.fillStyle = dark ? "rgba(20,22,21,.92)" : "rgba(255,253,248,.94)";
  ctx.strokeStyle = color;
  ctx.lineWidth = 4;
  ctx.fillRect(2, 2, 508, 92);
  ctx.strokeRect(2, 2, 508, 92);
  ctx.fillStyle = dark ? "#f5f2e9" : "#292821";
  ctx.font = "600 30px ui-monospace, SFMono-Regular, Menlo, monospace";
  const short = text.length > 29 ? `${text.slice(0, 28)}…` : text;
  ctx.fillText(short, 18, 59);
  const texture = new THREE.CanvasTexture(canvas);
  texture.colorSpace = THREE.SRGBColorSpace;
  const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: texture, transparent: true, depthTest: false }));
  sprite.scale.set(9.8, 1.84, 1);
  return sprite;
}

function addArc(scene: THREE.Scene, a: THREE.Vector3, b: THREE.Vector3, color: string, lift: number) {
  const mid = a.clone().add(b).multiplyScalar(.5);
  mid.y += lift;
  const points = new THREE.QuadraticBezierCurve3(a, mid, b).getPoints(30);
  const line = new THREE.Line(
    new THREE.BufferGeometry().setFromPoints(points),
    new THREE.LineBasicMaterial({ color, transparent: true, opacity: .52, depthWrite: false }),
  );
  scene.add(line);
}

function addInfrastructure(scene: THREE.Scene, nodes: MapNode[], links: MapLink[], dark: boolean) {
  const order = ["root_domain", "subdomain", "ip", "app", "service", "endpoint"];
  const grouped = new Map<string, MapNode[]>();
  for (const node of nodes) grouped.set(node.type, [...(grouped.get(node.type) ?? []), node]);
  const positions = new Map<string, THREE.Vector3>();
  const pickables: THREE.Object3D[] = [];
  let width = 28;
  order.forEach((type, row) => {
    const items = grouped.get(type) ?? [];
    width = Math.max(width, items.length * 8);
    items.forEach((node, index) => {
      const x = (index - (items.length - 1) / 2) * 8;
      const z = (row - 2.5) * 11;
      const color = palette(type, "infra");
      const group = new THREE.Group();
      group.position.set(x, 0, z);
      const plinth = new THREE.Mesh(
        new THREE.CylinderGeometry(2.25, 2.45, .35, 36),
        new THREE.MeshStandardMaterial({ color: dark ? "#343935" : "#ddd8cc", metalness: .25, roughness: .55 }),
      );
      plinth.position.y = .18;
      group.add(plinth);
      const ring = new THREE.Mesh(
        new THREE.TorusGeometry(2.15, .05, 8, 40),
        new THREE.MeshBasicMaterial({ color, transparent: true, opacity: .9 }),
      );
      ring.rotation.x = Math.PI / 2;
      ring.position.y = .39;
      group.add(ring);
      const material = new THREE.MeshStandardMaterial({ color, metalness: .34, roughness: .35, emissive: color, emissiveIntensity: dark ? .16 : .08 });
      let body: THREE.Mesh;
      switch (type) {
        case "root_domain":
        case "subdomain":
          body = new THREE.Mesh(new THREE.SphereGeometry(type === "root_domain" ? 1.55 : 1.35, 22, 16), material);
          body.position.y = 2.1;
          break;
        case "ip":
          body = new THREE.Mesh(new THREE.CylinderGeometry(1.3, 1.55, 2.3, 8), material);
          body.position.y = 1.65;
          break;
        case "service":
          body = new THREE.Mesh(new THREE.CylinderGeometry(1.5, 1.5, 1.45, 28), material);
          body.position.y = 1.3;
          break;
        case "endpoint":
          body = new THREE.Mesh(new THREE.BoxGeometry(2.4, 1.1, 1.6), material);
          body.position.y = 1.25;
          break;
        default:
          body = new THREE.Mesh(new THREE.BoxGeometry(2.8, 2, 1.8), material);
          body.position.y = 1.55;
      }
      body.userData.nodeId = node.id;
      group.add(body);
      pickables.push(body);
      const label = labelSprite(node.label, color, dark);
      if (label) { label.position.set(0, 4.6, 0); group.add(label); }
      scene.add(group);
      positions.set(node.id, new THREE.Vector3(x, 2.2, z));
    });
  });
  for (const link of links.slice(0, 1200)) {
    const from = positions.get(link.from);
    const to = positions.get(link.to);
    if (from && to && from !== to) addArc(scene, from, to, "#6aa7a4", 2.5 + from.distanceTo(to) * .12);
  }
  return { positions, pickables, extent: Math.max(width, 65) };
}

function addSourceCity(scene: THREE.Scene, nodes: MapNode[], links: MapLink[], dark: boolean) {
  const ordered = [...nodes].sort((a, b) => a.id.localeCompare(b.id));
  const columns = Math.max(1, Math.ceil(Math.sqrt(ordered.length)));
  const spacing = 3.6;
  const positions = new Map<string, THREE.Vector3>();
  const byType = new Map<string, { mesh: THREE.InstancedMesh; ids: string[]; count: number }>();
  for (const type of Object.keys(sourceColors)) {
    const count = ordered.filter(n => n.type === type).length;
    if (!count) continue;
    const material = new THREE.MeshStandardMaterial({ color: sourceColors[type], metalness: .18, roughness: .42, emissive: sourceColors[type], emissiveIntensity: dark ? .14 : .04 });
    const mesh = new THREE.InstancedMesh(new THREE.BoxGeometry(1, 1, 1), material, count);
    mesh.instanceMatrix.setUsage(THREE.StaticDrawUsage);
    scene.add(mesh);
    byType.set(type, { mesh, ids: [], count: 0 });
  }
  const dummy = new THREE.Object3D();
  ordered.forEach((node, index) => {
    const col = index % columns;
    const row = Math.floor(index / columns);
    const x = (col - (columns - 1) / 2) * spacing;
    const z = (row - (Math.ceil(ordered.length / columns) - 1) / 2) * spacing;
    const height = Math.min(19, Math.max(.35, Math.sqrt(node.lines ?? 0) * .58));
    const footprint = Math.min(2.8, Math.max(.55, .48 + Math.log2((node.size ?? 0) + 1) * .115));
    dummy.position.set(x, height / 2, z);
    dummy.scale.set(footprint, height, footprint);
    dummy.updateMatrix();
    const bucket = byType.get(node.type) ?? byType.get("other");
    if (bucket) { bucket.mesh.setMatrixAt(bucket.count, dummy.matrix); bucket.ids.push(node.id); bucket.count++; }
    positions.set(node.id, new THREE.Vector3(x, height, z));
    if (node.routes) {
      const mast = new THREE.Mesh(new THREE.CylinderGeometry(.055, .055, Math.min(7, 1.3 + node.routes * .7), 6), new THREE.MeshBasicMaterial({ color: "#c08b48" }));
      mast.position.set(x, height + Math.min(7, 1.3 + node.routes * .7) / 2, z);
      scene.add(mast);
    }
  });
  for (const bucket of byType.values()) bucket.mesh.instanceMatrix.needsUpdate = true;
  const seen = new Set<string>();
  for (const link of links) {
    if (seen.size >= 600) break;
    const from = positions.get(link.from);
    const to = positions.get(link.to);
    if (!from || !to || link.from === link.to) continue;
    const key = `${link.from}:${link.to}`;
    if (seen.has(key)) continue;
    seen.add(key);
    addArc(scene, from, to, link.relation === "handled_by" ? "#c08b48" : "#4b9da8", 3 + from.distanceTo(to) * .2);
  }
  for (const node of [...ordered].sort((a, b) => (b.routes ?? 0) - (a.routes ?? 0)).slice(0, 8)) {
    if (!node.routes) continue;
    const at = positions.get(node.id);
    const label = labelSprite(node.label, palette(node.type, "source"), dark);
    if (at && label) { label.position.set(at.x, at.y + 5, at.z); scene.add(label); }
  }
  return { positions, pickables: [...byType.values()].map(v => v.mesh), instanceIDs: new Map([...byType.values()].map(v => [v.mesh.uuid, v.ids])), extent: Math.max(30, columns * spacing) };
}

export function MapScene({ variant, nodes, links, onSelect }: {
  variant: "infra" | "source";
  nodes: MapNode[];
  links: MapLink[];
  onSelect: (id: string) => void;
}) {
  const host = React.useRef<HTMLDivElement>(null);
  const [error, setError] = React.useState("");
  const [view, setView] = React.useState<"3d" | "top">("3d");
  const [themeVersion, setThemeVersion] = React.useState(0);
  const cameraRef = React.useRef<THREE.PerspectiveCamera | null>(null);
  const controlsRef = React.useRef<OrbitControls | null>(null);
  const extentRef = React.useRef(50);
  const onSelectRef = React.useRef(onSelect);
  React.useEffect(() => { onSelectRef.current = onSelect; }, [onSelect]);
  React.useEffect(() => {
    const observer = new MutationObserver(() => setThemeVersion(value => value + 1));
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "data-theme-preset"] });
    return () => observer.disconnect();
  }, []);

  React.useEffect(() => {
    const element = host.current;
    if (!element) return;
    let renderer: THREE.WebGLRenderer;
    try { renderer = new THREE.WebGLRenderer({ antialias: true, powerPreference: "high-performance" }); }
    catch { setError("3D rendering is unavailable in this browser. Use the object list beside the map."); return; }
    setError("");
    const dark = document.documentElement.classList.contains("dark");
    const background = new THREE.Color(getComputedStyle(document.body).backgroundColor || (dark ? "#111714" : "#f1eee6"));
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    renderer.setSize(element.clientWidth, element.clientHeight);
    renderer.outputColorSpace = THREE.SRGBColorSpace;
    renderer.setClearColor(background);
    element.appendChild(renderer.domElement);
    const scene = new THREE.Scene();
    scene.background = background;
    scene.add(new THREE.AmbientLight("#ffffff", dark ? 1.35 : 1.65));
    const sun = new THREE.DirectionalLight("#ffffff", 2.1);
    sun.position.set(-25, 55, 30);
    scene.add(sun);
    const camera = new THREE.PerspectiveCamera(48, element.clientWidth / Math.max(1, element.clientHeight), .1, 1500);
    const built = variant === "infra" ? addInfrastructure(scene, nodes, links, dark) : addSourceCity(scene, nodes, links, dark);
    scene.fog = new THREE.Fog(background, Math.max(80, built.extent * .8), Math.max(230, built.extent * 3));
    const grid = new THREE.GridHelper(Math.max(240, built.extent * 1.4), 80, dark ? "#485249" : "#c5bfb2", dark ? "#303b33" : "#ddd8cc");
    grid.position.y = -.04;
    scene.add(grid);
    extentRef.current = built.extent;
    const distance = Math.max(48, built.extent * (variant === "source" ? 1.45 : 1.12));
    camera.position.set(distance * .62, distance * .66, distance);
    camera.lookAt(0, 0, 0);
    cameraRef.current = camera;
    const controls = new OrbitControls(camera, renderer.domElement);
    controls.enableDamping = true;
    controls.dampingFactor = .08;
    controls.maxPolarAngle = Math.PI * .48;
    controls.minDistance = 10;
    controls.maxDistance = 600;
    controlsRef.current = controls;
    const raycaster = new THREE.Raycaster();
    const pointer = new THREE.Vector2();
    let downX = 0, downY = 0;
    const onDown = (event: PointerEvent) => { downX = event.clientX; downY = event.clientY; };
    const onClick = (event: PointerEvent) => {
      if (Math.abs(event.clientX - downX) + Math.abs(event.clientY - downY) > 6) return;
      const rect = renderer.domElement.getBoundingClientRect();
      pointer.set((event.clientX - rect.left) / rect.width * 2 - 1, -(event.clientY - rect.top) / rect.height * 2 + 1);
      raycaster.setFromCamera(pointer, camera);
      const hit = raycaster.intersectObjects(built.pickables, false)[0];
      if (!hit) return;
      const id = hit.instanceId !== undefined && "instanceIDs" in built
        ? built.instanceIDs?.get(hit.object.uuid)?.[hit.instanceId]
        : hit.object.userData.nodeId as string | undefined;
      if (id) onSelectRef.current(id);
    };
    renderer.domElement.addEventListener("pointerdown", onDown);
    renderer.domElement.addEventListener("pointerup", onClick);
    const resize = new ResizeObserver(() => {
      const w = Math.max(1, element.clientWidth), h = Math.max(1, element.clientHeight);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
      renderer.setSize(w, h);
    });
    resize.observe(element);
    let frame = 0;
    const tick = () => { frame = requestAnimationFrame(tick); controls.update(); renderer.render(scene, camera); };
    tick();
    return () => {
      cancelAnimationFrame(frame);
      resize.disconnect();
      renderer.domElement.removeEventListener("pointerdown", onDown);
      renderer.domElement.removeEventListener("pointerup", onClick);
      controls.dispose();
      scene.traverse(object => {
        const mesh = object as THREE.Mesh;
        if (mesh.geometry) mesh.geometry.dispose();
        const materials = mesh.material ? (Array.isArray(mesh.material) ? mesh.material : [mesh.material]) : [];
        for (const material of materials) {
          const map = (material as THREE.SpriteMaterial).map;
          map?.dispose();
          material.dispose();
        }
      });
      renderer.dispose();
      renderer.domElement.remove();
      cameraRef.current = null;
      controlsRef.current = null;
    };
  }, [variant, nodes, links, themeVersion]);

  const resetCamera = React.useCallback((nextView: "3d" | "top") => {
    const camera = cameraRef.current, controls = controlsRef.current;
    if (!camera || !controls) return;
    const extent = extentRef.current;
    const distance = Math.max(48, extent * (variant === "source" ? 1.45 : 1.12));
    camera.position.set(nextView === "top" ? .01 : distance * .62, nextView === "top" ? distance * 1.5 : distance * .66, nextView === "top" ? .01 : distance);
    controls.target.set(0, 0, 0);
    controls.update();
    setView(nextView);
  }, [variant]);

  return <div className="relative h-[min(68vh,750px)] min-h-[440px] overflow-hidden rounded-md border bg-muted/30">
    <div ref={host} className="absolute inset-0" aria-hidden="true" />
    {error && <div className="absolute inset-0 grid place-items-center p-8 text-center text-sm text-muted-foreground">{error}</div>}
    <div className="pointer-events-none absolute left-3 top-3 rounded border bg-card/90 px-3 py-2 font-mono text-[12px] text-muted-foreground shadow-sm backdrop-blur-sm">Drag to orbit · Scroll to zoom · Click to inspect</div>
    <div className="absolute bottom-3 left-1/2 flex -translate-x-1/2 gap-1 rounded border bg-card/95 p-1 shadow-sm backdrop-blur-sm">
      <Button size="sm" variant={view === "3d" ? "secondary" : "ghost"} onClick={() => resetCamera("3d")}>3D</Button>
      <Button size="sm" variant={view === "top" ? "secondary" : "ghost"} onClick={() => resetCamera("top")}>Top</Button>
      <Button size="sm" variant="ghost" onClick={() => resetCamera(view)}>Fit</Button>
    </div>
  </div>;
}
