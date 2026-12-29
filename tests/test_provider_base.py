# -*- coding:utf-8 -*-
# pylint: disable=missing-docstring

import functools
import json
import logging
import os
import shutil
import subprocess

import jsonpath_ng.parser

# Generic Terraform-related ignore patterns
IGNORE_PATHS = [
    ".lineage",
    ".serial",
    ".terraform_version",
    ".version",
    ".resources.provider",
    ".check_results",
]
TAG_END_PATHS = [".id", "_id"]
NO_TEST_VALUE = "########"
IGNORE_RESOURCE_TYPES = [
    "random_string",
    "random_integer",
    "terraform_data",
]
IGNORE_END_PATHS = []
VARIABLES_FILE_NAME = ["resources.auto.tfvars"]
VARIABLES = ["region"]
SET_KEY_VALUES = ["resources", "tags"]
ID_PREFIX = "##id-"
ID_SUFFIX = "##"

LOG_HANDLER = logging.StreamHandler()
FORMATTER = logging.Formatter(
    "[%(asctime)s] "
    + "[%(levelname)8s]"
    + "[%(module)s.%(funcName)s():%(lineno)d]: "
    + "%(message)s",
    "%m/%d/%Y %H:%M:%S",
)
LOG_HANDLER.setFormatter(FORMATTER)
logging.basicConfig(level=logging.DEBUG, handlers=[LOG_HANDLER])
logging.getLogger("tpd_test").setLevel(logging.DEBUG)

terraform_vars = {}
for file_name in VARIABLES_FILE_NAME:
    file_path = os.path.abspath(os.path.join(os.path.dirname(__file__), file_name))
    if os.path.exists(file_path):
        with open(file_path, "r") as var_file:
            lines = var_file.readlines()
            for line in lines:
                line = line.strip()
                if line.startswith("#"):
                    continue
                elts = line.split("=")
                if len(elts) != 2:
                    continue
                terraform_vars[elts[0].strip()] = elts[1].strip().strip('"')


def get_test_file_names(test_path, prefix="step", suffix=".tf"):
    ret_file_names = []
    for tmp_file in os.listdir(test_path):
        if tmp_file.startswith(prefix) and tmp_file.endswith(suffix):
            ret_file_names.append(tmp_file)
    return sorted(ret_file_names)


def validate_value_ref(path, parent, value, ids, service_config):
    replace_value = None
    replace = None
    id_prefixes = service_config.get("id_prefixes", [])
    id_end_paths = TAG_END_PATHS + [
        ".attributes.{}".format(attribute_path.lstrip("."))
        for attribute_path in service_config.get("id_attribute_paths", [])
    ]

    if type(value) is str:
        value_items = value.split("-")
        if (
            len(value_items) == 2
            and len(value_items[1]) in [8, 32]
            and value_items[0] in id_prefixes
        ):
            replace = value

    for p in id_end_paths:
        if path.endswith(p):
            replace = value
            break
    if replace:
        if replace not in ids:
            ids[replace] = "{}{}{}".format(ID_PREFIX, len(ids.keys()), ID_SUFFIX)
        replace_value = ids[replace]

    if not replace_value and type(value) is str:
        tmp_value = value
        for var in terraform_vars:
            if terraform_vars[var] in tmp_value:
                tmp_value = tmp_value.replace(
                    terraform_vars[var], "###{}###".format(var)
                )
        if tmp_value != value:
            replace_value = tmp_value

    if replace_value:
        path_end = path.split(".")[-1]
        if type(parent) is list:
            parent[int(path_end)] = replace_value
        else:
            parent[path_end] = replace_value


def validate_dict_ref(path, json_ref, ids, service_config):
    for key, value in json_ref.items():
        validate_ref("{}.{}".format(path, key), json_ref, value, ids, service_config)


def validate_list_ref(path, json_ref, ids, service_config):
    for i in range(len(json_ref)):
        validate_ref(
            "{}.{}".format(path, i), json_ref, json_ref[i], ids, service_config
        )


@functools.cache
def compile_jsonpath(path):
    # Paths are relative to a resource instance "attributes" object
    return jsonpath_ng.parser.parse("$.{}".format(path))


def validate_ref(path, parent, value, ids, service_config):
    ignore_end_elements = service_config.get("ignore_end_elements", [])
    ignore_type_elements = service_config.get("ignore_type_elements", {})

    path_end = path.split(".")[-1]
    if path in IGNORE_PATHS or path_end in ignore_end_elements:
        if parent is not None:
            parent[path_end] = NO_TEST_VALUE
        return None
    for p in IGNORE_END_PATHS:
        if path.endswith(p):
            if parent is not None:
                parent[path_end] = NO_TEST_VALUE
            return None

    if type(value) is list and path == ".resources":
        # Remove resources that we do not want to store in the ref file
        value[:] = [
            resource
            for resource in value
            if not (
                isinstance(resource, dict)
                and resource.get("type") in IGNORE_RESOURCE_TYPES
            )
        ]

    if path_end == "type" and isinstance(value, str) and value in ignore_type_elements:
        ignored_paths = ignore_type_elements[value]

        if parent and "instances" in parent:
            for instance in parent["instances"]:
                if "attributes" in instance:
                    for ignored_path in ignored_paths:
                        compile_jsonpath(ignored_path).update(
                            instance["attributes"], NO_TEST_VALUE
                        )

    if type(value) is dict:
        validate_dict_ref(path, value, ids, service_config)
    elif type(value) is list:
        validate_list_ref(path, value, ids, service_config)
    elif type(value) is tuple:
        assert False, "Unexpected type tuple for path {}".format(path)
    else:
        validate_value_ref(path, parent, value, ids, service_config)
    return value

def is_set_collection(key, out_value, ref_value):
    # Some fields have multiple JSON representations. For example, tags use set
    # semantics only when represented as json arrays (python lists), tag maps use
    # normal dictionary comparison
    if type(out_value) is not list or type(ref_value) is not list:
        return False

    if key in SET_KEY_VALUES:
        return True

    return (
        key.endswith("s")
        and out_value
        and type(out_value[0]) is dict
        and "{}_id".format(key[:-1]) in out_value[0]
    )

def compare_json_dicts(path, dict_out, dict_ref, ids):
    keys_out = sorted(set(dict_out.keys()))
    keys_ref = sorted(set(dict_ref.keys()))
    assert len(keys_out) == len(keys_ref), (
        "Not the same keys number for path {}".format(path)
    )
    for key in keys_out:
        assert key in keys_ref, "Could not find key {}.{} in output".format(path, key)
    for key in keys_ref:
        assert key in keys_out, "Could not find key {}.{} in reference".format(
            path, key
        )
    for key in keys_out:
        if is_set_collection(key, dict_out[key], dict_ref[key]):
            compare_json_collections(
                "{}.{}".format(path, key),
                dict_out[key],
                dict_ref[key],
                ids,
                "set",
            )
        else:
            compare_json("{}.{}".format(path, key), dict_out[key], dict_ref[key], ids)


def compare_json_collections(path, out_values, ref_values, ids, collection_type):
    out_elements = list(out_values)
    ref_elements = list(ref_values)
    assert len(out_elements) == len(ref_elements)

    current_ids = ids.copy()
    found_indexes = set()
    for out_element in out_elements:
        errors = []
        for ref_index, ref_element in enumerate(ref_elements):
            if ref_index in found_indexes:
                continue
            candidate_ids = current_ids.copy()
            try:
                compare_json(
                    "{}".format(path),
                    out_element,
                    ref_element,
                    candidate_ids,
                )
            except AssertionError as error:
                errors.append(error)
                continue
            found_indexes.add(ref_index)
            current_ids = candidate_ids
            errors = []
            break
        if errors:
            assert False, "Could not match {} values for path {}, {}".format(
                collection_type, path, errors
            )


def compare_json_values(path, val_out, val_ref, ids):
    # do not check values that should be ignored
    if val_ref == NO_TEST_VALUE:
        return

    if val_out == val_ref:
        return

    # accept id change
    if val_out in ids and ids[val_out] == val_ref:
        return

    if (
        type(val_out) is str
        and type(val_ref) is str
        and val_out not in ids
        and val_out.startswith(ID_PREFIX)
        and val_ref.startswith(ID_PREFIX)
    ):
        ids[val_out] = val_ref
        return

    assert False, "Values {} and {} in path {} are different".format(
        val_out, val_ref, path
    )


def compare_json(path, out, ref, ids):
    if path in IGNORE_PATHS:
        print("Ignore path {}".format(path))
        return
    if type(ref) is str and ref == NO_TEST_VALUE:
        print("Ignore path {}".format(path))
        return
    assert type(out) is type(ref), "Incompatible type for path {}".format(path)
    if type(out) is dict:
        compare_json_dicts(path, out, ref, ids)
    elif type(out) is list:
        compare_json_collections(path, out, ref, ids, "list")
    elif type(out) is set:
        assert False, "Unexpected type set for path {}".format(path)
    elif type(out) is tuple:
        assert False, "Unexpected type tuple for path {}".format(path)
    else:
        compare_json_values(path, out, ref, ids)


def compare_json_files(output_file_name, ref_file_name, service_config):
    json_out = None
    try:
        with open(output_file_name, "r") as out_file:
            ids = {}
            json_out = validate_ref("", None, json.load(out_file), ids, service_config)
    except FileNotFoundError:
        assert False, "Could not load file, missing output file {}".format(
            output_file_name
        )
    except Exception as e:
        assert False, "Error validating output file {}: {}".format(output_file_name, e)

    genref = os.getenv("OSC_GENREF", "false").strip().lower() == "true"

    if genref:
        ref_exists = os.path.exists(ref_file_name)
        regenerate = True

        if ref_exists:
            with open(ref_file_name, "r") as tmp_file:
                json_ref = json.load(tmp_file)

            try:
                compare_json("", json_out, json_ref, {})
                print(
                    "Reference file {} is semantically equal, skipping regeneration".format(
                        ref_file_name
                    )
                )
                regenerate = False
            except AssertionError:
                print("Reference file {} differs, regenerating".format(ref_file_name))

        if regenerate:
            print(
                "Generating reference file {} from {}".format(
                    ref_file_name, output_file_name
                )
            )
            with open(ref_file_name, "w") as ref_file:
                ref_file.write(json.dumps(json_out, indent=4))

        return

    print("Comparing {} with {}".format(output_file_name, ref_file_name))
    try:
        with open(ref_file_name, "r") as tmp_file:
            json_ref = json.load(tmp_file)
    except FileNotFoundError:
        assert False, "Could not compare files, missing reference file {}".format(
            ref_file_name
        )
    compare_json("", json_out, json_ref, {})


def check_recreation(plan_json_path):
    try:
        with open(plan_json_path, "r") as f:
            plan = json.load(f)
    except FileNotFoundError:
        return []

    changes = []

    resource_changes = plan.get("resource_changes", [])
    for change in resource_changes:
        actions = change.get("change", {}).get("actions", [])
        resource_type = change.get("type", "unknown")
        resource_name = change.get("name", "unknown")
        path = change.get("address", f"{resource_type}.{resource_name}")

        if set(actions) == {"delete", "create"}:
            changes.append(
                {
                    "path": path,
                    "actions": actions,
                }
            )

    return changes


def create_provider_test_metaclass(root_dir, resource_filter=None):
    class ProviderTestMeta(type):
        def __new__(cls, name, bases, attrs):
            logger = logging.getLogger("tpd_test")

            def skip_tests(test_name):
                if os.path.exists("tests_to_fix.json"):
                    with open("tests_to_fix.json") as t_file:
                        skips = json.load(t_file)
                        return test_name in skips
                return False

            def create_test_func(resource, test_name, test_path):
                def func(self, tmp_path):
                    self.exec_test(test_name, test_path, tmp_path)

                func.__name__ = "test_{}_{}".format(resource, test_name)
                return func

            for resource in os.listdir(root_dir):
                if resource_filter and not resource_filter(resource):
                    continue

                path = "{}/{}".format(root_dir, resource)
                if not os.path.isdir(path):
                    logger.warning("Unexpected file: '%s'", path)
                    continue
                if resource.startswith("."):
                    continue
                for test in os.listdir(path):
                    path = "{}/{}/{}".format(root_dir, resource, test)
                    if not os.path.isdir(path):
                        logger.warning("Unexpected file: '%s'", path)
                        continue
                    logger.debug("Build test: '%s'", path)
                    func = create_test_func(resource, test, path)
                    if skip_tests(func.__name__):
                        logger.debug(
                            " %s is skipped at moment, But it must be fixed\n",
                            func.__name__,
                        )
                        continue
                    attrs[func.__name__] = func
            return type.__new__(cls, name, bases, attrs)

    return ProviderTestMeta


class BaseProviderTest:
    service_config = None

    @classmethod
    def setup_class(cls):
        cls.logger = logging.getLogger("tpd_test")
        cls.log = ""
        cls.error = False

    def setup_method(self, method):
        self.error = False
        self.work_dir = None
        self.original_dir = None
        self.log = """
==========
Log: {}
==========
        """.format(method.__name__)

    def run_cmd(self, cmd, exp_ret_code=0):
        self.logger.debug("Exec: %s", cmd)

        # If TF_LOG is set, passthrough stdout/stderr for debugging
        tf_log = os.environ.get("TF_LOG", "").upper()
        capture_output = tf_log not in ["TRACE", "DEBUG", "INFO", "WARN", "ERROR"]

        proc = subprocess.Popen(
            cmd,
            shell=True,
            stdout=subprocess.PIPE if capture_output else None,
            stderr=subprocess.PIPE if capture_output else None,
            cwd=self.work_dir,
        )
        stdout_bytes, stderr_bytes = proc.communicate()

        stdout = stdout_bytes.decode("utf-8") if stdout_bytes else ""
        stderr = stderr_bytes.decode("utf-8") if stderr_bytes else ""

        if proc.returncode != exp_ret_code:
            self.error = True
            if capture_output:
                self.log += "\nERROR:\nCMD '{}' failed\nStdout: {}\nStderr: {}".format(
                    cmd, stdout, stderr
                )
            else:
                self.log += "\nERROR:\nCMD '{}' failed with return code {}".format(
                    cmd, proc.returncode
                )
            print(self.log)
            assert False, "Incorrect return code {}, expected {}".format(
                proc.returncode, exp_ret_code
            )

        return stdout, stderr

    def exec_test_step(self, tf_file_path, out_file_path, is_first_step=True):
        self.logger.debug("Exec step : {}".format(tf_file_path))
        self.log += "\nTerraform validate:\n{}".format(
            self.run_cmd("terraform validate -no-color")[0]
        )

        plan_json_path = out_file_path.replace(".out", ".plan.json")
        plan_file_path = out_file_path.replace(".out", ".tfplan")

        self.run_cmd(
            "terraform plan -out={} -lock=false -no-color".format(plan_file_path)
        )
        self.run_cmd(
            "terraform show -json {} > {}".format(plan_file_path, plan_json_path)
        )

        if not is_first_step:
            changes = check_recreation(plan_json_path)
            if changes:
                err = "resource replacement:\n"
                for change in changes:
                    err += "  - {} (actions: {})\n".format(
                        change["path"], change["actions"]
                    )
                self.log += "\n" + err
                assert False, err

        self.log += "\nTerraform plan:\n{}".format(
            self.run_cmd("terraform plan -lock=false -no-color")[0]
        )
        self.log += "\nTerraform apply:\n{}".format(
            self.run_cmd("terraform apply -auto-approve -lock=false -no-color")[0]
        )
        self.log += "\nTerraform show:\n{}".format(
            self.run_cmd("terraform show -no-color")[0]
        )
        self.run_cmd("terraform state pull > {}".format(out_file_path))

    def exec_test(self, test_name, test_path, tmp_path):
        self.work_dir = str(tmp_path)
        self.original_dir = os.getcwd()

        test_root = os.path.dirname(__file__)
        provider_files = [
            "provider.tf",
            "variables.tf",
            "resources.auto.tfvars",
            "random.tf",
        ]
        for file_name in provider_files:
            src_file = os.path.join(test_root, file_name)
            if os.path.exists(src_file):
                shutil.copy2(src_file, self.work_dir)

        provider_dirs = ["terraform.d", "certs", "policies"]
        for dir_name in provider_dirs:
            src_dir = os.path.join(test_root, dir_name)
            if os.path.exists(src_dir):
                os.symlink(src_dir, os.path.join(self.work_dir, dir_name))

        try:
            self.logger.debug("Start test: '%s' in %s", test_name, self.work_dir)

            self.run_cmd("terraform init -no-color")
            stdout, _ = self.run_cmd("terraform version -no-color")
            self.log += "\nVERSION:{}\n".format("\n".join(stdout.splitlines()[:2]))

            tf_file_names = get_test_file_names(test_path, prefix="step", suffix=".tf")
            if not tf_file_names:
                assert False, "No step found in test directory"
            for i, tf_file_name in enumerate(tf_file_names):
                tf_file_path = os.path.join(test_path, tf_file_name)
                self.logger.debug("Process step: %s", tf_file_name)
                self.log += "\n*** step {} ***\n".format(tf_file_path)

                test_tf_path = os.path.join(self.work_dir, "test.tf")
                shutil.copy2(tf_file_path, test_tf_path)

                with open(test_tf_path) as tmp_file:
                    self.log += "\nTest file:\n{}".format(tmp_file.read())

                out_file_path = tf_file_path.replace(".tf", ".out")
                ref_file_path = tf_file_path.replace(".tf", ".ref")
                is_first_step = i == 0
                self.exec_test_step(tf_file_path, out_file_path, is_first_step)

                compare_json_files(out_file_path, ref_file_path, self.service_config)
        except Exception:
            self.error = True
            raise
        finally:
            test_failed = self.error
            try:
                self.run_cmd("terraform destroy -auto-approve -no-color")
            except Exception:
                if not test_failed:
                    raise
                self.logger.exception("Terraform cleanup failed after test failure")
