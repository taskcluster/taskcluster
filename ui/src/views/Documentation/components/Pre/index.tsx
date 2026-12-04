import { styled, type Theme } from '@mui/material/styles';
import hljs from 'highlight.js';
import {
  type ComponentPropsWithoutRef,
  isValidElement,
  type ReactNode,
  useContext,
} from 'react';
import Code from '../../../../components/Code';
import { SiteSpecificContext } from '../../../../components/SiteSpecific';
import { THEME } from '../../../../utils/constants';

const styles = ({ theme }: { theme: Theme }) => ({
  width: '100%',
  fontSize: theme.typography.fontSize,
  margin: `${theme.spacing(3)} 0`,
  padding: '12px 18px',
  backgroundColor: THEME.PRIMARY_DARK,
  borderRadius: 3,
  overflow: 'auto',
  '& code': {
    fontFamily: theme.mixins.highlight.fontFamily,
    lineHeight: 1.4,
    color: THEME.PRIMARY_TEXT_DARK,
  },
});

const PlainPre = styled('pre')(styles);
const HighlightedPre = styled(Code)(styles);

export default function Pre({ children }: { children?: ReactNode }) {
  const substitute = useContext(SiteSpecificContext);

  if (
    !isValidElement<ComponentPropsWithoutRef<'code'>>(children) ||
    typeof children.props.children !== 'string'
  ) {
    return <PlainPre>{children}</PlainPre>;
  }

  const text = substitute
    ? substitute(children.props.children)
    : children.props.children;
  const language = children.props.className?.match(/^language-(\S+)$/)?.[1];

  if (language && hljs.getLanguage(language)) {
    return <HighlightedPre language={language}>{text}</HighlightedPre>;
  }

  return (
    <PlainPre>
      <code>{text}</code>
    </PlainPre>
  );
}
