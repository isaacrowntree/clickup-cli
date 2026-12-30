# patch-v3-spec.jq — Normalises the ClickUp V3 OpenAPI spec for oapi-codegen.
#
# Since the 2026-12-30 spec, a property that points at a shared schema is
# written as a one-element allOf beside its description:
#
#   "type": {"description": "The type of the room.",
#            "allOf": [{"$ref": "#/components/schemas/ChatRoomType"}]}
#
# oapi-codegen turns each of those into an empty struct of its own
# (ChatChannelType struct{}), so a string enum no longer decodes and the
# shared type's fields vanish. A one-element allOf of a $ref means the $ref:
# collapse it. The description, example, deprecated and default (null) beside
# it are documentation only; the referenced schema keeps its own.
walk(
  if type == "object"
     and (.allOf | type) == "array"
     and (.allOf | length) == 1
     and (.allOf[0] | type) == "object"
     and (.allOf[0] | keys) == ["$ref"]
  then .allOf[0]
  else .
  end
)

# ChatChannel's timestamps are declared as strings, but the API sends epoch
# milliseconds (numbers), and latest_comment_at / room_updated_at can be null.
# As strings, `chat list` failed to decode any channel. Patched to int64.
| .components.schemas.ChatChannel.properties |= (
    reduce ("created_at", "updated_at", "latest_comment_at", "room_updated_at") as $f (.;
      if has($f) then .[$f] |= (del(.type) + {type: "integer", format: "int64"}) else . end)
  )
| .components.schemas.ChatChannel.properties.latest_comment_at.nullable = true
| .components.schemas.ChatChannel.properties.room_updated_at.nullable = true
