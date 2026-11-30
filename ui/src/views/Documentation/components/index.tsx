import type { ComponentPropsWithoutRef } from 'react';
import Anchor from './Anchor';
import Blockquote from './Blockquote';
import HeaderWithAnchor from './HeaderWithAnchor';
import Paragraph from './Paragraph';
import Table from './Table';
import ListItem from './ListItem';
import List from './List';
import Code from './Code';
import Pre from './Pre';

type HeadingType = 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6';

const heading =
  (type: HeadingType) => (props: ComponentPropsWithoutRef<HeadingType>) => (
    <HeaderWithAnchor type={type} {...props} />
  );

export default {
  a: Anchor,
  h1: heading('h1'),
  h2: heading('h2'),
  h3: heading('h3'),
  h4: heading('h4'),
  h5: heading('h5'),
  h6: heading('h6'),
  p: Paragraph,
  table: Table,
  blockquote: Blockquote,
  li: ListItem,
  code: Code,
  pre: Pre,
  ul: List,
};
