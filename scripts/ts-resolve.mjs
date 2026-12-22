// Lets Node load web/src modules that import each other without a file extension, as Vite
// and tsc (moduleResolution "bundler") allow: a relative specifier that does not resolve is
// tried again with ".ts". Import this first, then import the TypeScript source dynamically,
// since static imports are resolved before this module runs.
import { registerHooks } from 'node:module';

registerHooks({
  resolve(specifier, context, nextResolve) {
    try {
      return nextResolve(specifier, context);
    } catch (err) {
      if (err?.code !== 'ERR_MODULE_NOT_FOUND' || !/^\.{1,2}\//.test(specifier) || specifier.endsWith('.ts')) throw err;
      return nextResolve(`${specifier}.ts`, context);
    }
  },
});
