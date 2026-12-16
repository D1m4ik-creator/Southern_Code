import { dirname, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const layers = ["shared", "entities", "features", "widgets", "views", "app"];
const sliceLayers = new Set(["entities", "features", "widgets", "views"]);

function locate(file) {
  const [folder, layer, slice, ...internal] = relative(root, file).split(sep);
  if (folder === "app") return { layer: "app" };
  if (folder === "src" && layers.includes(layer)) {
    return { layer, slice, internal };
  }
}

export const boundaries = {
  meta: {
    type: "problem",
    schema: [],
    messages: {
      upward: "FSD: слой {{from}} не может импортировать слой {{to}}.",
      sibling: "FSD: слайсы одного слоя не могут импортировать друг друга.",
      publicApi: "FSD: импортируйте слайс через его публичный index.",
    },
  },
  create(context) {
    const file = context.physicalFilename;
    const from = locate(file);
    if (!from) return {};

    function check(source) {
      const specifier = source?.value;
      if (typeof specifier !== "string") return;

      let target;
      if (specifier.startsWith("@/")) {
        target = resolve(root, "src", specifier.slice(2));
      } else if (specifier.startsWith("./") || specifier.startsWith("../")) {
        target = resolve(dirname(file), specifier);
      } else {
        return;
      }

      const to = locate(target);
      if (!to) return;
      if (layers.indexOf(to.layer) > layers.indexOf(from.layer)) {
        context.report({
          node: source,
          messageId: "upward",
          data: { from: from.layer, to: to.layer },
        });
        return;
      }
      if (!sliceLayers.has(to.layer)) return;
      if (from.layer === to.layer) {
        if (from.slice !== to.slice) {
          context.report({ node: source, messageId: "sibling" });
        }
        return;
      }

      const [entry, ...nested] = to.internal;
      if (
        !to.slice ||
        nested.length ||
        (entry && !/^index(?:\.[cm]?[jt]sx?)?$/.test(entry))
      ) {
        context.report({ node: source, messageId: "publicApi" });
      }
    }

    return {
      ImportDeclaration: (node) => check(node.source),
      ExportNamedDeclaration: (node) => check(node.source),
      ExportAllDeclaration: (node) => check(node.source),
      ImportExpression: (node) => check(node.source),
      TSImportType: (node) =>
        check(
          (node.source ?? node.argument)?.literal ??
            node.source ??
            node.argument,
        ),
      TSExternalModuleReference: (node) => check(node.expression),
      CallExpression(node) {
        if (
          node.callee.type === "Identifier" &&
          node.callee.name === "require"
        ) {
          check(node.arguments[0]);
        }
      },
    };
  },
};
