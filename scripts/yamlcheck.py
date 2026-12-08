# Fails on duplicate keys, which PyYAML normally ignores but GitHub Actions rejects.
import sys, yaml
class Strict(yaml.SafeLoader): pass
def no_dupes(loader, node, deep=False):
    keys = [loader.construct_object(k, deep=deep) for k, _ in node.value]
    for k in keys:
        if keys.count(k) > 1:
            sys.exit(f"duplicate key '{k}' in the block starting at line {node.start_mark.line + 1}")
    return loader.construct_mapping(node, deep)
Strict.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, no_dupes)
for path in sys.argv[1:]:
    yaml.load(open(path), Strict)
print("YAML OK, no duplicate keys")
