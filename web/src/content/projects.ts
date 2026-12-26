// Home page project cards. A project with an `image` gets a screenshot card that opens
// its demo, or its "Try it" link, or its repo when it has neither; one without gets a
// "coming soon" preview card. Only list public repos, and only add links to pages that are
// live and that anyone can open.
export type Project = {
  title: string;
  description: string;
  tags: string[];
  repo: string;
  // A sample version to look at, opened by the card's "Demo" button.
  demo?: string;
  // The version people can really use, opened by the card's "Try it" button: the tool
  // itself, or a public Claude page.
  tryIt?: string;
  image?: { src: string; width: number; height: number; alt: string };
  preview?: { badge: string; label: string };
};

export const projects: Project[] = [
  {
    title: "canyon-sim",
    description:
      "Explore a real Utah canyon in 3D, in the weather it's having right now or any you pick. Drive its roads and find 13 kinds of animals that live there.",
    tags: ["TypeScript", "three.js", "Python"],
    repo: "https://github.com/chasechipres/canyon-sim",
    tryIt: "https://chasechipres.github.io/canyon-sim/",
    image: {
      src: "/projects/canyon-sim.jpg",
      width: 800,
      height: 500,
      alt: "A green car on a dirt road up Tollgate Canyon, with trees on the left, a dry hillside on the right, and its speed and the road's name at the bottom",
    },
  },
  {
    title: "whiteboard",
    description:
      "Practice coding interviews with a coach that nudges you toward the idea, never the answer. Python runs right in your browser.",
    tags: ["TypeScript", "Next.js", "Pyodide", "Claude Code"],
    repo: "https://github.com/chasechipres/whiteboard",
    demo: "https://chasechipres.github.io/whiteboard/",
    tryIt: "https://claude.ai/artifact/MBa3khqjmSqYHX2zAomfZv",
    image: {
      src: "/projects/whiteboard.jpg",
      width: 800,
      height: 500,
      alt: "Whiteboard mid-problem: the problem on the left, Python code with failing tests on the right, and the coach's hints below",
    },
  },
  {
    title: "playlist-porter",
    description:
      "Import CSV playlists into Spotify, ordered like a DJ set if you like. No track limits.",
    tags: ["JavaScript", "Spotify Web API", "OAuth PKCE"],
    repo: "https://github.com/chasechipres/playlist-porter",
    tryIt: "https://chasechipres.github.io/playlist-porter/",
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
