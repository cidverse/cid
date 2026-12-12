import { fileURLToPath } from 'node:url';
import { defineConfig } from '@rspress/core';

export default defineConfig({
  // content lives next to the config
  root: '.',
  base: '/',
  title: 'CID',
  description: 'Platform-agnostic CI/CD CLI and workflow generator.',
  // default locale: served without prefix, also gets the root llms.txt / llms-full.txt
  lang: 'en',
  locales: [
    {
      lang: 'en',
      label: 'English',
      title: 'CID',
      description: 'Platform-agnostic CI/CD CLI and workflow generator.',
    },
    {
      lang: 'de',
      label: 'Deutsch',
      title: 'CID',
      description: 'Plattformunabhängige CI/CD-CLI und Workflow-Generator.',
    },
  ],
  llms: true,
  darkMode: 'dark',
  globalStyles: fileURLToPath(new URL('./theme/styles.css', import.meta.url)),
  route: {
    // llms output in doc_build contains .md files
    exclude: ['doc_build/**', 'README.md', 'rspress.config.ts', 'theme/**'],
  },
  themeConfig: {
    socialLinks: [
      { icon: 'github', mode: 'link', content: 'https://github.com/cidverse/cid' },
    ],
    editLink: {
      docRepoBaseUrl: 'https://github.com/cidverse/cid/tree/main/docs',
    },
    footer: {
      message: 'Powered by Rspress',
    },
  },
});
