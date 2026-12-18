import Image from "next/image";
import PreviewCard from "@/components/PreviewCard";
import ProjectCard from "@/components/ProjectCard";
import { profileLinks } from "@/content/links";
import { projects } from "@/content/projects";
import styles from "./page.module.css";

export default function Home() {
  return (
    <main>
      <section className={styles.hero}>
        <div className={styles.intro}>
          <h1 className={styles.title}>Chase Chipres</h1>
          <p className={styles.lead}>From iOS apps to backend systems.</p>
          <p className={styles.body}>
            I like finding a problem that bugs me and building my way out of it. Most of the projects
            below started that way.
          </p>
          <p className={styles.location}>Seattle, WA · SoCal born and raised</p>
          <ul className={styles.links}>
            {profileLinks.map((link) => (
              <li key={link.label}>
                <a className={styles.pill} href={link.href} {...link.external}>
                  {link.label}
                </a>
              </li>
            ))}
          </ul>
        </div>
        <Image
          className={styles.photo}
          src="/hero.jpg"
          alt="Rooftop selfie at sunset above the Seattle skyline"
          width={1600}
          height={1200}
          priority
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
                demoLabel={project.demoLabel}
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
