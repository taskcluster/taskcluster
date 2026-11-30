declare module 'virtual:reference-descriptions' {
  import type { ComponentType } from 'react';

  const descriptions: Record<string, ComponentType>;
  export default descriptions;
}
