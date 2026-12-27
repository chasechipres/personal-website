import type { Metadata } from "next";
import HeroPhoto from "@/components/HeroPhoto";
import PreviewCard from "@/components/PreviewCard";
import ProfileLink from "@/components/ProfileLink";
import ProjectCard from "@/components/ProjectCard";
import { profileLinks } from "@/content/links";
import { projects } from "@/content/projects";
import styles from "./page.module.css";

export const metadata: Metadata = { alternates: { canonical: "/" } };

export default function Home() {
  return (
    <main id="main" tabIndex={-1}>
      <section className={styles.hero}>
        <div className={styles.intro}>
          <h1 className={styles.title}>Chase Chipres</h1>
          <p className={styles.lead}>
            <span>Software Engineer</span> <span>Problem Solver</span>
          </p>
          <p className={styles.body}>
            I&apos;m endlessly curious, so I always have a new idea in the works, and I spend my free time bringing
            them to life. I enjoy experimenting, troubleshooting and refining until everything clicks. Here&apos;s
            what I&apos;ve been&nbsp;building.
          </p>
          <p className={styles.location}>Seattle, WA · SoCal born and raised</p>
          <ul className={styles.links}>
            {profileLinks.map((link) => (
              <li key={link.label}>
                <ProfileLink className={styles.pill} link={link} />
              </li>
            ))}
          </ul>
        </div>
        <HeroPhoto
          className={styles.photo}
          alt="Rooftop selfie at sunset above the Seattle skyline"
        />
      </section>

      <section className={styles.projects} aria-labelledby="projects-title">
        <h2 id="projects-title" className={styles.sectionTitle}>
          Projects
        </h2>
        <div className={styles.grid}>
          {projects.map((project) =>
            project.image ? (
              <ProjectCard
                key={project.title}
                title={project.title}
                description={project.description}
                tags={project.tags}
                repo={project.repo}
                demo={project.demo}
                tryIt={project.tryIt}
                image={project.image}
              />
            ) : (
              <PreviewCard
                key={project.title}
                title={project.title}
                description={project.description}
                tags={project.tags}
                repo={project.repo}
                badge={project.preview?.badge ?? "Coming soon"}
                previewLabel={project.preview?.label ?? `Preview of ${project.title}`}
              />
            ),
          )}
        </div>
      </section>
    </main>
  );
}
