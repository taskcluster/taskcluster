import { type ComponentPropsWithoutRef, useContext } from 'react';
import { SiteSpecificContext } from '../../../../components/SiteSpecific';

export default function Code({
  children,
  ...props
}: ComponentPropsWithoutRef<'code'>) {
  const substitute = useContext(SiteSpecificContext);

  return (
    <code {...props}>
      {substitute && typeof children === 'string'
        ? substitute(children)
        : children}
    </code>
  );
}
