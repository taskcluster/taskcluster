import { compareVersions, validate } from 'compare-versions';
import { titleCase } from 'title-case';

const DEFAULT_MIN_VERSION = 'v45.0.0';

export interface Section {
  id: number;
  version: string;
  audience: string;
  markdown: string;
}

export interface Filters {
  version: string;
  from: string;
  to: string;
  q: string;
  audience: string;
  all: boolean;
}

/**
 * Split the changelog into one section per version and audience
 */
export function parseSections(changelog: string): Section[] {
  const sections: Section[] = [];
  let version = '';
  let audience = '';
  let content: string[] = [];
  const pushSection = () => {
    sections.push({
      id: sections.length,
      version,
      audience,
      markdown: content.join('\n'),
    });
  };

  for (const line of changelog.split('\n')) {
    if (line.startsWith('## ')) {
      if (version) {
        pushSection();
      }

      version = line.slice(3);
      audience = '';
      content = [];
    } else if (line.startsWith('### ')) {
      if (audience) {
        pushSection();
        content = [];
      }

      audience = titleCase(line.slice(4).toLowerCase());
    } else {
      content.push(line);
    }
  }

  if (version && content.length) {
    pushSection();
  }

  return sections;
}

export function filterSections(
  sections: Section[],
  { version, from, to, q, audience, all }: Filters
) {
  const query = q.toLowerCase();
  let min = all ? '' : DEFAULT_MIN_VERSION;
  let max = '';

  if (validate(from)) {
    min = from;
  }

  if (validate(to)) {
    max = to;
  }

  return sections.filter(section => {
    if (audience && section.audience.toLowerCase() !== audience.toLowerCase()) {
      return false;
    }

    if (query && !section.markdown.toLowerCase().includes(query)) {
      return false;
    }

    if (version) {
      return section.version.toLowerCase().includes(version.toLowerCase());
    }

    if (!min && !max) {
      return true;
    }

    if (!validate(section.version)) {
      return false;
    }

    if (min && compareVersions(section.version, min) < 0) {
      return false;
    }

    if (max && compareVersions(section.version, max) > 0) {
      return false;
    }

    return true;
  });
}
