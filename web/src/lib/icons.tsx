// Our own small icon set, drawn on a grid of 20 with round line ends.
const paths = {
  overview: "M3 5h14M5 5v9M10 5v6M15 5v9M3 16.5h4M8 13.5h4M13 16.5h4",
  models: "M3 6l7-3 7 3-7 3zM3 10l7 3 7-3M3 14l7 3 7-3",
  chat: "M4 4h12v9H9l-4 3.5V13H4zM7.5 8.5h5",
  voice: "M10 3a2.5 2.5 0 00-2.5 2.5v4a2.5 2.5 0 005 0v-4A2.5 2.5 0 0010 3M5 9.500a5 5 0 0010 0M10 14.500V17M7.500 17h5",
  pictures: "M3 4h14v12H3zM3 13l4-4 3.500 3.500L13 10l4 3.500M13 7.500a.8.8 0 100-.1",
  projects: "M6 4v12M6 8c0 3 8 1 8 5M6 4.5a1 1 0 100-.1M6 16.5a1 1 0 100-.1M14 14.5a1 1 0 100-.1",
  terminal: "M3 4h14v12H3zM6 8l2.5 2L6 12M10.5 12.5H14",
  sources: "M7 3v4M13 3v4M5 7h10v3a5 5 0 01-10 0zM10 15v3",
  logs: "M5 4h10M5 8h10M5 12h6M5 16h8",
  settings: "M3 6h7M14 6h3M12 4v4M3 14h3M10 14h7M8 12v4",
  search: "M9 3.5a5.5 5.5 0 100 11 5.5 5.5 0 000-11M13 13l4 4",
  list: "M4 5h12M4 10h12M4 15h7",
  paste: "M7 4H5v13h10V4h-2M7 3h6v3H7z",
  more: "M5 10h.01M10 10h.01M15 10h.01",
  play: "M7 4.5v11l8.5-5.5z",
  eject: "M4.5 12L10 5l5.5 7zM4.5 15.5h11",
  close: "M5.5 5.5l9 9M14.5 5.5l-9 9",
  load: "M10 3v9M6 8.5l4 4 4-4M4 16.5h12",
  trash: "M4 6h12M8 6V4h4v2M6 6l.7 10.5h6.6L14 6",
  plus: "M10 4v12M4 10h12",
  send: "M10 16V4M5 9l5-5 5 5",
  stop: "M6 6h8v8H6z",
  user: "M10 10a3 3 0 100-6 3 3 0 000 6M4 17c.6-3.4 3-5 6-5s5.400 1.600 6 5",
  key: "M7.500 12.500a3.500 3.500 0 110-7 3.500 3.500 0 010 7M10.500 9.500H17v3M14 9.500v2.500",
  folder: "M3 5h5l2 2h7v9H3z",
  file: "M5 3h6l4 4v10H5zM11 3v4h4",
  undo: "M7 5L3.500 8.500 7 12M4 8.500h7.500a4 4 0 010 8H8",
  speed: "M4 14a7 7 0 1112 0M10 13l3-5",
  power: "M10 3v7M6 5.500a6 6 0 108 0",
  restart: "M15.500 10a5.500 5.500 0 11-1.700-4M14.500 2.500V6H11",
  leave: "M8 4H4v12h4M9 10h8M13.500 6.500L17 10l-3.500 3.500",
} as const;
export type IconName = keyof typeof paths;

/** One icon in the current text colour. Always next to a text or a label. */
export const Icon = ({ name }: { name: IconName }) => (
  <svg className="icon" viewBox="0 0 20 20" aria-hidden="true"><path d={paths[name]} /></svg>
);
