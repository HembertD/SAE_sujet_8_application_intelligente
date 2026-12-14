#!/usr/bin/env node
/**
 * Convertit les traces brutes V8 Chromium collectées par Playwright (JSCOV_DIR)
 * en rapport de couverture Istanbul (lignes, statements, branches, fonctions)
 * mappé sur les fichiers sources d'origine (`src/gui/frontend/src/*.js`) via sourcemaps Vite.
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import v8ToIstanbul from 'v8-to-istanbul';
import libCoverage from 'istanbul-lib-coverage';
import libReport from 'istanbul-lib-report';
import reports from 'istanbul-reports';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const FRONTEND_DIR = path.resolve(__dirname, '..');
const DIST_ASSETS_DIR = path.join(FRONTEND_DIR, 'dist', 'assets');
const SRC_DIR = path.join(FRONTEND_DIR, 'src');

async function main() {
  const jscovDir = process.argv[2] || process.env.JSCOV_DIR;
  if (!jscovDir || !fs.existsSync(jscovDir)) {
    console.error(`[coverage-js] Répertoire JSCOV_DIR introuvable : ${jscovDir || '(non défini)'}`);
    process.exit(1);
  }

  const files = fs
    .readdirSync(jscovDir)
    .filter((f) => f.endsWith('.json'))
    .map((f) => path.join(jscovDir, f));

  if (files.length === 0) {
    console.error(`[coverage-js] Aucune trace V8 collectée dans ${jscovDir}.`);
    process.exit(1);
  }

  const coverageMap = libCoverage.createCoverageMap({});
  const bundleCache = new Map();

  for (const file of files) {
    const raw = JSON.parse(fs.readFileSync(file, 'utf-8'));
    const entries = Array.isArray(raw) ? raw : raw.result || [];

    for (const entry of entries) {
      if (!entry.url || !Array.isArray(entry.functions)) continue;
      let pathname = '';
      try {
        pathname = new URL(entry.url).pathname;
      } catch {
        continue;
      }
      if (!pathname.startsWith('/assets/') || !pathname.endsWith('.js')) continue;

      const basename = path.basename(pathname);
      const bundlePath = path.join(DIST_ASSETS_DIR, basename);
      const mapPath = `${bundlePath}.map`;
      if (!fs.existsSync(bundlePath) || !fs.existsSync(mapPath)) continue;

      let cached = bundleCache.get(bundlePath);
      if (!cached) {
        const source = fs.readFileSync(bundlePath, 'utf-8');
        const sourcemap = JSON.parse(fs.readFileSync(mapPath, 'utf-8'));
        cached = { source, sourcemap };
        bundleCache.set(bundlePath, cached);
      }

      const converter = v8ToIstanbul(bundlePath, 0, {
        source: cached.source,
        sourceMap: { sourcemap: cached.sourcemap },
      });
      await converter.load();
      converter.applyCoverage(entry.functions);
      const istanbulData = converter.toIstanbul();

      for (const [filePath, fileCov] of Object.entries(istanbulData)) {
        const resolved = path.resolve(filePath);
        // Conserve uniquement les fichiers sources du frontend (exclut les polyfills Vite)
        if (!resolved.startsWith(SRC_DIR)) continue;
        const normalized = { ...fileCov, path: path.relative(FRONTEND_DIR, resolved) };
        coverageMap.merge({ [normalized.path]: normalized });
      }
    }
  }

  if (coverageMap.files().length === 0) {
    console.error('[coverage-js] Aucun fichier source frontend mappé (vérifiez sourcemap: true dans vite.config.js).');
    process.exit(1);
  }

  const context = libReport.createContext({
    dir: path.join(jscovDir, 'report'),
    coverageMap,
  });

  console.log('\n===================== JS Frontend Coverage (V8 -> Istanbul) =====================');
  reports.create('text', { skipFull: false }).execute(context);
  reports.create('text-summary').execute(context);
}

main().catch((err) => {
  console.error('[coverage-js] Erreur inattendue :', err);
  process.exit(1);
});
