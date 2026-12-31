"""Prints the settings without the entries that drop a reason to run: "Ignore" and "Servers".

usage: bare.py settings.json > bare.json     (to report the numbers with and without them)
"""
import json, sys

settings = json.load(open(sys.argv[1]))
settings["Ignore"], settings["Servers"] = [], []
json.dump(settings, sys.stdout, indent=1)
