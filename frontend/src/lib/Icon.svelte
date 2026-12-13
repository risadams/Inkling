<script lang="ts" module>
  // The shell's line icons, from the brand canvas: drawn in the text's colour, two units wide.
  type Shape = ['path' | 'rect' | 'circle', Record<string, string>]
  const PATHS = {
    mail: [['rect', { x: '3', y: '5', width: '18', height: '14', rx: '2' }], ['path', { d: 'm3.5 7.5 8.5 6.5 8.5-6.5' }]],
    calendar: [['rect', { x: '3.5', y: '5', width: '17', height: '15', rx: '2' }], ['path', { d: 'M3.5 10h17M8 3v4M16 3v4' }]],
    search: [['circle', { cx: '11', cy: '11', r: '7' }], ['path', { d: 'm20 20-3.5-3.5' }]],
    refresh: [['path', { d: 'M21 12a9 9 0 1 1-2.6-6.4M21 3v6h-6' }]],
    keys: [['rect', { x: '2.5', y: '6', width: '19', height: '12', rx: '2' }], ['path', { d: 'M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10' }]],
    settings: [['path', { d: 'M4 7h9M17 7h3M4 17h3M11 17h9' }], ['circle', { cx: '15', cy: '7', r: '2' }], ['circle', { cx: '9', cy: '17', r: '2' }]],
    pen: [['path', { d: 'M15.5 4.5l4 4L8 20H4v-4zM13 7l4 4' }]],
    inbox: [['path', { d: 'M3 13l3-8h12l3 8v5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18zM3 13h5l1.5 2.5h5L16 13h5' }]],
    star: [['path', { d: 'M12 3.5l2.6 5.4 5.9.8-4.3 4.1 1 5.8-5.2-2.8-5.2 2.8 1-5.8-4.3-4.1 5.9-.8z' }]],
    draft: [['path', { d: 'M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5' }]],
    sent: [['path', { d: 'M20.5 3.5 10 14M20.5 3.5 14 20.5l-4-6.5-6.5-4z' }]],
    tag: [['path', { d: 'M3.5 12.3V4.8a1.3 1.3 0 0 1 1.3-1.3h7.5l8.2 8.2a1.4 1.4 0 0 1 0 2l-6.8 6.8a1.4 1.4 0 0 1-2 0z' }], ['circle', { cx: '8.5', cy: '8.5', r: '1.5' }]],
    plus: [['path', { d: 'M12 5v14M5 12h14' }]],
    minus: [['path', { d: 'M5 12h14' }]],
    archive: [['rect', { x: '3', y: '4', width: '18', height: '5', rx: '1.5' }], ['path', { d: 'M5 9v9.5A1.5 1.5 0 0 0 6.5 20h11a1.5 1.5 0 0 0 1.5-1.5V9M10 13h4' }]],
    trash: [['path', { d: 'M4 6.5h16M9 6.5v-2h6v2M6 6.5l1 13a1.5 1.5 0 0 0 1.5 1.5h7a1.5 1.5 0 0 0 1.5-1.5l1-13M10 10.5v6M14 10.5v6' }]],
    spam: [['path', { d: 'M12 3.5 2.5 20h19zM12 10v4M12 17v.01' }]],
    restore: [['path', { d: 'M3 12a9 9 0 1 0 2.6-6.4M3 3v6h6' }]],
    reply: [['path', { d: 'M9 7 4 12l5 5M4 12h9a7 7 0 0 1 7 7' }]],
    forward: [['path', { d: 'm15 7 5 5-5 5M20 12h-9a7 7 0 0 0-7 7' }]],
    lock: [['rect', { x: '5', y: '10.5', width: '14', height: '10', rx: '2' }], ['path', { d: 'M8.5 10.5V7.5a3.5 3.5 0 0 1 7 0v3' }]],
    clip: [['path', { d: 'M20 11.5l-8.2 8.2a5 5 0 0 1-7-7l8.5-8.5a3.3 3.3 0 0 1 4.7 4.7l-8.5 8.5a1.7 1.7 0 0 1-2.4-2.4l7.8-7.8' }]],
    image: [['rect', { x: '3', y: '4', width: '18', height: '16', rx: '2' }], ['circle', { cx: '8.5', cy: '9', r: '1.75' }], ['path', { d: 'M3 17l5.5-5.5 6 6M4 3l17 18' }]],
    check: [['path', { d: 'M5 12.5l4.5 4.5L19 7.5' }]],
    left: [['path', { d: 'm15 6-6 6 6 6' }]],
    right: [['path', { d: 'm9 6 6 6-6 6' }]],
    down: [['path', { d: 'm6 9 6 6 6-6' }]],
    close: [['path', { d: 'M6 6l12 12M18 6 6 18' }]],
    clock: [['circle', { cx: '12', cy: '12', r: '8.5' }], ['path', { d: 'M12 7.5V12l3 2' }]],
    download: [['path', { d: 'M12 4v11M7.5 10.5 12 15l4.5-4.5M5 19.5h14' }]],
    printer: [['path', { d: 'M7 9V4h10v5M7 17H5a1.5 1.5 0 0 1-1.5-1.5v-5A1.5 1.5 0 0 1 5 9h14a1.5 1.5 0 0 1 1.5 1.5v5A1.5 1.5 0 0 1 19 17h-2' }], ['rect', { x: '7', y: '14', width: '10', height: '6', rx: '1' }]],
    window: [['path', { d: 'M13 4h7v7M20 4l-8.5 8.5M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10' }]],
    // An account's glyph in the rail: its provider's, or one of the pictures to choose from.
    gmail: [['rect', { x: '3', y: '5', width: '18', height: '14', rx: '2' }], ['path', { d: 'M7.5 15.5V9.5l4.5 3.7 4.5-3.7v6' }]],
    microsoft: [
      ['rect', { x: '4', y: '4', width: '7', height: '7', rx: '1' }],
      ['rect', { x: '13', y: '4', width: '7', height: '7', rx: '1' }],
      ['rect', { x: '4', y: '13', width: '7', height: '7', rx: '1' }],
      ['rect', { x: '13', y: '13', width: '7', height: '7', rx: '1' }],
    ],
    at: [['circle', { cx: '12', cy: '12', r: '4' }], ['path', { d: 'M16 8v5a3 3 0 0 0 6 0v-1a10 10 0 1 0-3.9 7.9' }]],
    briefcase: [['rect', { x: '3', y: '7.5', width: '18', height: '12.5', rx: '2' }], ['path', { d: 'M9 7.5V5.5a1.5 1.5 0 0 1 1.5-1.5h3A1.5 1.5 0 0 1 15 5.5v2M3 13h18' }]],
    home: [['path', { d: 'M3.5 11.5 12 4l8.5 7.5M6 9.5V20h12V9.5M10 20v-5.5h4V20' }]],
    person: [['circle', { cx: '12', cy: '8.5', r: '3.5' }], ['path', { d: 'M5 19.5a7 7 0 0 1 14 0' }]],
    building: [['path', { d: 'M5 20.5v-15a1 1 0 0 1 1-1h8a1 1 0 0 1 1 1v15M15 10.5h3a1 1 0 0 1 1 1v9M3 20.5h18M8.5 8.5h3M8.5 12.5h3M8.5 16.5h3' }]],
    book: [['path', { d: 'M5 4.5h11a3 3 0 0 1 3 3v12H8a3 3 0 0 1-3-3zM5 16.5a3 3 0 0 1 3-3h11M9 8.5h6' }]],
    // Tasks and People, from the second canvas.
    tasks: [['path', { d: 'M4 6.5l2 2 3.5-3.5M4 15.5l2 2 3.5-3.5M13 7h7M13 16h7' }]],
    people: [['circle', { cx: '9', cy: '8.5', r: '3.5' }], ['path', { d: 'M2.5 19.5a6.5 6.5 0 0 1 13 0M16 5.3a3.5 3.5 0 0 1 0 6.4M18 14.2a6.5 6.5 0 0 1 3.5 5.3' }]],
    sun: [['circle', { cx: '12', cy: '12', r: '4' }], ['path', { d: 'M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4' }]],
    late: [['circle', { cx: '12', cy: '12', r: '8.5' }], ['path', { d: 'M12 7.5V12l3 2' }]],
    list: [['path', { d: 'M8.5 7H20M8.5 12H20M8.5 17H20M4 7h.01M4 12h.01M4 17h.01' }]],
    done: [['path', { d: 'M5 12.5l4.5 4.5L19 7.5' }]],
    // For the right-click menus.
    replyAll: [['path', { d: 'M12 7 7 12l5 5M7 12h6a7 7 0 0 1 7 7M7 7l-5 5 5 5' }]],
    copy: [['rect', { x: '8', y: '8', width: '12', height: '12', rx: '2' }], ['path', { d: 'M16 8V5.5A1.5 1.5 0 0 0 14.5 4h-9A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8' }]],
    cut: [['circle', { cx: '6.5', cy: '17.5', r: '2.5' }], ['circle', { cx: '17.5', cy: '17.5', r: '2.5' }], ['path', { d: 'M8.3 15.7 18 4M15.7 15.7 6 4' }]],
    paste: [['path', { d: 'M9 4.5h6v3H9zM9 6H6.5A1.5 1.5 0 0 0 5 7.5v11A1.5 1.5 0 0 0 6.5 20h11a1.5 1.5 0 0 0 1.5-1.5v-11A1.5 1.5 0 0 0 17.5 6H15' }]],
    plain: [['path', { d: 'M9 4.5h6v3H9zM9 6H6.5A1.5 1.5 0 0 0 5 7.5v11A1.5 1.5 0 0 0 6.5 20h11a1.5 1.5 0 0 0 1.5-1.5v-11A1.5 1.5 0 0 0 17.5 6H15M9 12h6M12 12v5' }]],
    all: [['path', { d: 'M4 8V5.5A1.5 1.5 0 0 1 5.5 4H8M16 4h2.5A1.5 1.5 0 0 1 20 5.5V8M20 16v2.5a1.5 1.5 0 0 1-1.5 1.5H16M8 20H5.5A1.5 1.5 0 0 1 4 18.5V16M9 12h6' }]],
    open: [['path', { d: 'M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5' }]],
    eye: [['path', { d: 'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z' }], ['circle', { cx: '12', cy: '12', r: '3' }]],
    filter: [['path', { d: 'M4 5h16l-6 7.5V19l-4-2v-4.5z' }]],
    words: [['path', { d: 'M4 7h16M4 12h10M4 17h7M17 14l3 3-3 3' }]],
    propose: [['circle', { cx: '12', cy: '13', r: '7.5' }], ['path', { d: 'M12 9.5V13l2.5 1.5M9 3h6' }]],
    fromFile: [['path', { d: 'M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5M12 11v6M9 14l3 3 3-3' }]],
    ring: [['circle', { cx: '12', cy: '12', r: '8.5' }], ['path', { d: 'M8 12.3l2.8 2.7L16 9.5' }]],
  } satisfies Record<string, Shape[]>
  export type IconName = keyof typeof PATHS
</script>

<script lang="ts">
  let { name, size = 16 }: { name: IconName; size?: number } = $props()
</script>

<svg class="icon" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
  {#each PATHS[name] as [tag, attributes], i (i)}<svelte:element this={tag} {...attributes} />{/each}
</svg>

<style>
  .icon {
    flex: none;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
</style>
