export interface JsonSchema {
  $id?: string;
  title?: string;
  description?: string;
  [keyword: string]: unknown;
}
