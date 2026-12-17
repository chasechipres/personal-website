// Home page project cards. A project with a `demo` gets a screenshot card that opens
// the demo; one without gets a "coming soon" preview card. Only list public repos, and
// only add a demo link where a real one is live.
export type Project = {
  title: string;
  description: string;
  tags: string[];
  repo: string;
  demo?: string;
  image?: { src: string; width: number; height: number; alt: string };
  preview?: { badge: string; label: string };
};

export const projects: Project[] = [
  {
    title: "playlist-porter",
    description:
      "Import CSV playlists into Spotify, ordered like a DJ set if you like. No track limits, and your files never leave your browser.",
    tags: ["JavaScript", "Spotify Web API", "OAuth PKCE"],
    repo: "https://github.com/chasechipres/playlist-porter",
    demo: "https://chasechipres.github.io/playlist-porter/",
    image: {
      src: "/projects/playlist-porter.jpg",
      width: 800,
      height: 500,
      alt: "The playlist-porter page: a short intro and an example playlist's energy curve, each track a dot coloured by its key",
    },
  },
  {
    title: "fine-print",
    description:
      "A news-driven trading agent: Claude reads the filings behind each morning's gappers, code decides the trades, and hard limits guard every order.",
    tags: ["Python", "Claude Code", "MCP"],
    repo: "https://github.com/chasechipres/fine-print",
    preview: {
      badge: "Live dashboard — coming soon",
      label: "Preview of the upcoming live trading dashboard",
    },
  },
];
