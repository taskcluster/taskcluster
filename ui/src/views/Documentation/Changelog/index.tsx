import { useEffect, useMemo, useRef } from 'react';
import { useHistory, useLocation } from 'react-router-dom';
import Autocomplete from '@mui/material/Autocomplete';
import Chip from '@mui/material/Chip';
import FormControlLabel from '@mui/material/FormControlLabel';
import Grid from '@mui/material/Grid';
import Switch from '@mui/material/Switch';
import TextField from '@mui/material/TextField';
import { styled, type SxProps, type Theme } from '@mui/material/styles';
import Markdown from '../../../components/Markdown';
import changelog from '../../../../../CHANGELOG.md?raw';
import { type Filters, filterSections, parseSections } from './sections';

const SECTIONS = parseSections(changelog);
const VERSIONS = [...new Set(SECTIONS.map(section => section.version))];
const AUDIENCES = [
  ...new Set(SECTIONS.map(section => section.audience)),
].filter(Boolean);
const VERSION_FILTERS = [
  ['version', 'Choose version'],
  ['from', 'Version from'],
  ['to', 'Version to'],
] as const;
const HIGHLIGHT = 'changelog-search';

const rootSx: SxProps<Theme> = {
  [`& ::highlight(${HIGHLIGHT})`]: {
    backgroundColor: 'secondary.main',
  },
};
const sectionSx: SxProps<Theme> = theme => ({
  paddingBottom: theme.spacing(2),
  borderBottom: `1px dotted ${theme.palette.divider}`,
});
const markdownSx: SxProps<Theme> = {
  '& summary': {
    cursor: 'pointer',
  },
  '& summary::marker': {
    color: 'secondary.main',
  },
};

const VersionButton = styled('button')({
  cursor: 'pointer',
  background: 'none',
  border: 'none',
  padding: 0,
  font: 'inherit',
  color: 'inherit',
});

function readFilters(search: string): Filters {
  const params = new URLSearchParams(search);

  return {
    version: params.get('version') ?? '',
    from: params.get('from') ?? '',
    to: params.get('to') ?? '',
    q: params.get('q') ?? '',
    audience: params.get('audience') ?? '',
    all: params.get('all') === 'true',
  };
}

function useSearchHighlight(query: string) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!query || !ref.current || !globalThis.CSS?.highlights) {
      return;
    }

    const pattern = new RegExp(
      query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'),
      'gi'
    );
    const highlight = new Highlight();

    for (const element of ref.current.querySelectorAll('[data-section]')) {
      const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);

      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        for (const match of node.textContent?.matchAll(pattern) ?? []) {
          highlight.add(
            new StaticRange({
              startContainer: node,
              startOffset: match.index,
              endContainer: node,
              endOffset: match.index + match[0].length,
            })
          );
        }
      }
    }

    CSS.highlights.set(HIGHLIGHT, highlight);

    return () => {
      CSS.highlights.delete(HIGHLIGHT);
    };
  });

  return ref;
}

export default function Changelog() {
  const location = useLocation();
  const history = useHistory();
  const filters = useMemo(
    () => readFilters(location.search),
    [location.search]
  );
  const sections = useMemo(() => filterSections(SECTIONS, filters), [filters]);
  const setFilter = <K extends keyof Filters>(key: K, value: Filters[K]) => {
    const params = new URLSearchParams(location.search);

    if (value) {
      params.set(key, String(value));
    } else {
      params.delete(key);
    }

    history.replace({ search: params.toString() });
  };
  const toggleFilter = (key: 'version' | 'audience', value: string) =>
    setFilter(
      key,
      filters[key].toLowerCase() === value.toLowerCase() ? '' : value
    );

  const ref = useSearchHighlight(filters.q);

  return (
    <Grid ref={ref} container spacing={1} sx={rootSx}>
      {VERSION_FILTERS.map(([key, label]) => (
        <Grid key={key} size={4}>
          <Autocomplete
            options={VERSIONS}
            freeSolo
            value={filters[key] || null}
            inputValue={filters[key]}
            onChange={(_event, value) => setFilter(key, value ?? '')}
            onInputChange={(_event, value) => setFilter(key, value)}
            renderInput={params => (
              <TextField {...params} label={label} fullWidth />
            )}
          />
        </Grid>
      ))}
      <Grid size={4}>
        <TextField
          label="Search for a keyword"
          value={filters.q}
          fullWidth
          onChange={event => setFilter('q', event.target.value)}
        />
      </Grid>
      <Grid size={4}>
        <Autocomplete
          options={AUDIENCES}
          freeSolo
          value={filters.audience || null}
          inputValue={filters.audience}
          onChange={(_event, value) => setFilter('audience', value ?? '')}
          onInputChange={(_event, value) => setFilter('audience', value)}
          renderInput={params => (
            <TextField {...params} label="Audience" fullWidth />
          )}
        />
      </Grid>
      <Grid size={4}>
        <FormControlLabel
          sx={{ marginTop: 2 }}
          control={
            <Switch
              checked={filters.all}
              onChange={event => setFilter('all', event.target.checked)}
            />
          }
          label="Include old versions"
        />
      </Grid>
      {sections.map(section => (
        <Grid key={section.id} size={12} sx={sectionSx}>
          <h1>
            <VersionButton
              type="button"
              onClick={() => toggleFilter('version', section.version)}>
              {section.version}
            </VersionButton>
            {section.audience && (
              <Chip
                sx={{ marginLeft: 2 }}
                size="small"
                color="primary"
                label={section.audience}
                clickable
                onClick={() => toggleFilter('audience', section.audience)}
              />
            )}
          </h1>
          <Markdown data-section allowHtml sx={markdownSx}>
            {section.markdown}
          </Markdown>
        </Grid>
      ))}
    </Grid>
  );
}
