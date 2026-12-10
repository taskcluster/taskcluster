import { describe, expect, it } from 'vitest';
import { type Filters, filterSections, parseSections } from './sections';

const changelog = `# Change Log

## v50.1.0
### DEPLOYERS
Deploy **Worker** things
### WORKER-DEPLOYERS
Much changes
## v50.0.0
Very version
## v44.0.0
### USERS
Worker wow
## Older Releases
Not tracked
`;

const sections = parseSections(changelog);
const noFilters: Filters = {
  version: '',
  from: '',
  to: '',
  q: '',
  audience: '',
  all: false,
};
const sectionLabels = (filters: Partial<Filters>) =>
  filterSections(sections, { ...noFilters, ...filters }).map(s =>
    `${s.version} ${s.audience}`.trim()
  );

describe('parseSections', () => {
  it('splits sections by version and audience', () => {
    expect(
      sections.map(({ version, audience, markdown }) => [
        version,
        audience,
        markdown.trim(),
      ])
    ).toEqual([
      ['v50.1.0', 'Deployers', 'Deploy **Worker** things'],
      ['v50.1.0', 'Worker-Deployers', 'Much changes'],
      ['v50.0.0', '', 'Very version'],
      ['v44.0.0', 'Users', 'Worker wow'],
      ['Older Releases', '', 'Not tracked'],
    ]);
  });
});

describe('filterSections', () => {
  it('hides versions before v45 unless old versions are included', () => {
    expect(sectionLabels({})).toEqual([
      'v50.1.0 Deployers',
      'v50.1.0 Worker-Deployers',
      'v50.0.0',
    ]);
    expect(sectionLabels({ all: true })).toHaveLength(5);
  });

  it('searches case-insensitively', () => {
    expect(sectionLabels({ q: 'WORKER', all: true })).toEqual([
      'v50.1.0 Deployers',
      'v44.0.0 Users',
    ]);
  });

  it('filters by audience case-insensitively', () => {
    expect(sectionLabels({ audience: 'worker-deployers' })).toEqual([
      'v50.1.0 Worker-Deployers',
    ]);
  });

  it('filters by version case-insensitively, ignoring the version range', () => {
    expect(sectionLabels({ version: 'V44', from: 'v50.0.0' })).toEqual([
      'v44.0.0 Users',
    ]);
  });

  it('filters by version range', () => {
    expect(sectionLabels({ from: 'v44.0.0', to: 'v50.0.0' })).toEqual([
      'v50.0.0',
      'v44.0.0 Users',
    ]);
  });

  it.each(['v', 'v50.', 'x'])('ignores the partial version %j', from => {
    expect(sectionLabels({ from })).toEqual(sectionLabels({}));
  });
});
