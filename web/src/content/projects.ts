// Home page project cards. A project with an `image` gets a screenshot card that opens
// its demo, or its repo when there's no hosted demo; one without gets a "coming soon"
// preview card. Only list public repos, and only add a demo link where a real one is live.
export type Project = {
  title: string;
  description: string;
  tags: string[];
  repo: string;
  demo?: string;
  // Public Claude page version of the project, opened by the card's "Try it" button.
  claude?: string;
  image?: { src: string; width: number; height: number; alt: string };
  preview?: { badge: string; label: string };
};

export const projects: Project[] = [
  {
    title: "Whiteboard",
    description:
      "Practice coding interviews with a coach that nudges you toward the idea, never the answer. Python runs right in your browser.",
    tags: ["TypeScript", "Next.js", "Pyodide", "Claude Code"],
    repo: "https://github.com/chasechipres/whiteboard",
    demo: "https://chasechipres.github.io/whiteboard/",
    claude: "https://claude.ai/artifact/MBa3khqjmSqYHX2zAomfZv",
    image: {
      src: "/projects/whiteboard.jpg",
      width: 800,
      height: 500,
      alt: "Whiteboard mid-problem: the problem on the left, Python code with failing tests on the right, and the coach's hints below",
    },
  },
  {
    title: "Runway",
    description:
      "A private money overview that runs on your own computer: bank accounts through Plaid, budgets with this month's pace, and insights from Claude.",
    tags: ["TypeScript", "Next.js", "Plaid", "SQLite", "Claude Code"],
    repo: "https://github.com/chasechipres/runway",
    demo: "https://chasechipres.github.io/runway/",
    image: {
      src: "/projects/runway.jpg",
      width: 800,
      height: 500,
      alt: "Runway's overview in demo mode with made-up data: four summary cards and a year of cash flow bars",
    },
  },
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
