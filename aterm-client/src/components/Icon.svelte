<script lang="ts" module>
  // One picture, one meaning: Copy is two sheets and Duplicate is a new one.
  const PATHS = {
    close: "M4 4l8 8M12 4l-8 8",
    home: "M2 7.5l6-5 6 5M3.5 6.5v7h9v-7",
    plus: "M8 3v10M3 8h10",
    more: "M3 7a1 1 0 1 1 0 2 1 1 0 0 1 0-2zM8 7a1 1 0 1 1 0 2 1 1 0 0 1 0-2zM13 7a1 1 0 1 1 0 2 1 1 0 0 1 0-2z",
    settings: "M2 4.5h7M12 4.5h2M2 11.5h2M7 11.5h7M10.5 3v3M5.5 10v3",
    reopen: "M5.5 3.5L2.5 6.5l3 3M2.5 6.5H10a3.5 3.5 0 0 1 0 7H7",
    duplicate: "M4.5 2.5h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-7a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2zM8 5.5v5M5.5 8h5",
    copy: "M7 5.5h5A1.5 1.5 0 0 1 13.5 7v5a1.5 1.5 0 0 1-1.5 1.5H7A1.5 1.5 0 0 1 5.5 12V7A1.5 1.5 0 0 1 7 5.5zM10.5 3.5V3A1.5 1.5 0 0 0 9 1.5H3A1.5 1.5 0 0 0 1.5 3v6A1.5 1.5 0 0 0 3 10.5h.5",
    check: "M3 8.5l3.5 3.5L13 4.5",
    pin: "M6 1.8h4l-.6 4.2 2.4 2.4v1H4.2v-1L6.6 6zM8 9.4v5",
    find: "M7 2.5a4.5 4.5 0 1 1 0 9 4.5 4.5 0 0 1 0-9zM10.5 10.5L14 14",
    connectors: "M6 1.8v3.4M10 1.8v3.4M4 5.2h8v2.3a4 4 0 0 1-8 0zM8 11.5v3",
    prev: "M10 3L5 8l5 5",
    next: "M6 3l5 5-5 5",
    up: "M3 10l5-5 5 5",
    down: "M3 6l5 5 5-5",
    back: "M13.5 8h-11M7 3.5L2.5 8 7 12.5",
    rotate: "M13 8a5 5 0 1 1-1.7-3.75M11.5 1.5v3h-3",
    download: "M8 2v8M4.5 7L8 10.5 11.5 7M3 13.5h10",
    files: "M4 1.8h5l3 3v9.4H4zM9 1.8v3h3",
    docs: "M2.5 3h4A1.5 1.5 0 0 1 8 4.5V13.5A1.5 1.5 0 0 0 6.5 12h-4zM13.5 3h-4A1.5 1.5 0 0 0 8 4.5v9A1.5 1.5 0 0 1 9.5 12h4z",
    views: "M2.5 2.5h4v4h-4zM9.5 2.5h4v4h-4zM2.5 9.5h4v4h-4zM9.5 9.5h4v4h-4z",
    browser: "M8 1.8a6.2 6.2 0 1 1 0 12.4A6.2 6.2 0 0 1 8 1.8zM1.8 8h12.4M8 1.8c-4 3.8-4 8.6 0 12.4M8 1.8c4 3.8 4 8.6 0 12.4",
    terminal: "M2 3h12v10H2zM4.5 6l2 2-2 2M8.5 10.5h3",
    speaker: "M2.5 6h3l4-3v10l-4-3h-3zM11.5 5.5a3.5 3.5 0 0 1 0 5",
    mic: "M8 1.8a2 2 0 0 1 2 2v4a2 2 0 0 1-4 0v-4a2 2 0 0 1 2-2zM3.8 7.5a4.2 4.2 0 0 0 8.4 0M8 11.7v2.5",
    stop: "M4.5 4.5h7v7h-7z",
    popout: "M9.5 2.5h4v4M13.5 2.5L8 8M11.5 9.5v3a1 1 0 0 1-1 1h-7a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1h3",
  } as const;
  export type IconName = keyof typeof PATHS;
  export const ICONS = Object.keys(PATHS) as IconName[];
</script>

<script lang="ts">
  let { name, filled = false, size = 18 }: { name: IconName; filled?: boolean; size?: number } = $props();
</script>

<svg viewBox="0 0 16 16" width={size} height={size} aria-hidden="true" focusable="false" data-icon={name}>
  <path d={PATHS[name]} fill={filled ? "currentColor" : "none"} stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
</svg>

<style>
  svg { flex: none; }
</style>
