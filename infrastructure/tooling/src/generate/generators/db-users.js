import path from 'node:path';
import { Schema } from '@taskcluster/lib-postgres';
import { readRepoFile, writeRepoFile } from '../../utils/index.js';

export const tasks = [
  {
    title: 'Users in DB Deployment Docs',
    requires: ['db-schema-serializable'],
    provides: [],
    run: async (requirements, _utils) => {
      const schema = Schema.fromSerializable(requirements['db-schema-serializable']);
      const services = schema.access.serviceNames().sort();

      const docsFile = path.join('ui', 'docs', 'manual', 'deploying', 'database.mdx');
      const content = await readRepoFile(docsFile);
      const adminUser = ` * \`<prefix>\` -- admin user`;
      const serviceUsers = services.map(s => ` * \`<prefix>_${s}\` -- user for Taskcluster ${s} service`).join('\n');
      const newContent = content.replace(
        /(\{\/\* USERLIST BEGIN \*\/\})(?:.|\n)*(\{\/\* USERLIST END \*\/\})/m,
        `$1\n${adminUser}\n${serviceUsers}\n$2`
      );

      if (content !== newContent) {
        await writeRepoFile(docsFile, newContent);
      }
    },
  },
];
