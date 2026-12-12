// Draws Inkling's icons from the pictures in build/icons, through the Chromium the browser
// tests use: npm run icons. Every icon is committed, and the build only uses them.
//
//   build/appicon.png            1024, the tile edge to edge (Linux, and the source Wails names)
//   build/windows/icon.ico       16 to 256: the bold small tile up to 64, the fine one above
//   build/darwin/icons.icns      16 to 1024 on macOS's icon grid, with the Dock's shadow
//   build/icons/tray.png         64, the bold tile: the tray on Windows and Linux
//   build/icons/tray-unread.png  64, the same with a rose dot, while there is unread mail
//   build/icons/tray-template.png  44, one colour: the macOS menu bar, which tints it
import { Buffer } from "node:buffer";
import { readFile, writeFile } from "node:fs/promises";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

const build = fileURLToPath(new URL("../../build/", import.meta.url));
const svg = async (name) => readFile(build + "icons/" + name, "utf8");

// As the browser tests do: Edge on Windows, where it is always there; else Playwright's own.
const browser = await chromium.launch({
  channel:
    process.env.PLAYWRIGHT_CHANNEL ??
    (process.platform === "win32" ? "msedge" : undefined),
});
const page = await browser.newPage();
async function draw(picture, px) {
  await page.setViewportSize({ width: px, height: px });
  const sized = picture.replace("<svg ", `<svg width="${px}" height="${px}" `);
  await page.setContent(
    `<style>html,body{margin:0;background:transparent}svg{display:block}</style>${sized}`,
  );
  return page.screenshot({
    omitBackground: true,
    clip: { x: 0, y: 0, width: px, height: px },
  });
}

const [tile, small, mac, template, unread] = await Promise.all(
  ["tile.svg", "tile-small.svg", "mac.svg", "tray-template.svg", "tray-unread.svg"].map(svg),
);
const windowsTile = (px) => draw(px <= 64 ? small : tile, px);

// An .ico is a list of pictures, each here a PNG.
async function ico(sizes) {
  const pngs = [];
  for (const px of sizes) pngs.push(await windowsTile(px)); // one at a time: they share the page
  const head = Buffer.alloc(6 + 16 * sizes.length);
  head.writeUInt16LE(0, 0);
  head.writeUInt16LE(1, 2);
  head.writeUInt16LE(sizes.length, 4);
  let at = head.length;
  sizes.forEach((px, i) => {
    const e = 6 + 16 * i;
    head.writeUInt8(px >= 256 ? 0 : px, e);
    head.writeUInt8(px >= 256 ? 0 : px, e + 1);
    head.writeUInt16LE(1, e + 4);
    head.writeUInt16LE(32, e + 6);
    head.writeUInt32LE(pngs[i].length, e + 8);
    head.writeUInt32LE(at, e + 12);
    at += pngs[i].length;
  });
  return Buffer.concat([head, ...pngs]);
}

// An .icns is a list of typed pictures, each here a PNG.
async function icns(types) {
  const parts = [];
  for (const [type, px] of types) {
    const png = await draw(px <= 64 ? small : mac, px);
    const h = Buffer.alloc(8);
    h.write(type, 0, "latin1");
    h.writeUInt32BE(png.length + 8, 4);
    parts.push(h, png);
  }
  const body = Buffer.concat(parts);
  const h = Buffer.alloc(8);
  h.write("icns", 0, "latin1");
  h.writeUInt32BE(body.length + 8, 4);
  return Buffer.concat([h, body]);
}

await writeFile(build + "appicon.png", await draw(tile, 1024));
await writeFile(
  build + "windows/icon.ico",
  await ico([16, 24, 32, 48, 64, 256]),
);
await writeFile(
  build + "darwin/icons.icns",
  await icns([
    ["icp4", 16],
    ["icp5", 32],
    ["icp6", 64],
    ["ic07", 128],
    ["ic08", 256],
    ["ic09", 512],
    ["ic10", 1024],
    ["ic11", 32],
    ["ic12", 64],
    ["ic13", 256],
    ["ic14", 512],
  ]),
);
await writeFile(build + "icons/tray.png", await draw(small, 64));
await writeFile(build + "icons/tray-unread.png", await draw(unread, 64));
await writeFile(build + "icons/tray-template.png", await draw(template, 44));
await browser.close();
