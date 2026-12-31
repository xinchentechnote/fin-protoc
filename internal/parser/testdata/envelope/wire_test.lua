-- Run the generated dissectors on the same bytes as golden_test.go.
-- Stub just the Wireshark API used here. Track which bytes each field consumes.
local dir = assert(arg[1])
assert(loadfile(dir .. "/grammar_full.lua"))

local function field(name) return name end
base = { DEC = 10, OCT = 8 }
ProtoField = { uint32 = field, int = field, char = field }
function Proto() return { fields = {} } end

local function loadDissector(file)
    local registered
    DissectorTable = {
        get = function()
            return { add = function(_, _, proto) registered = proto end }
        end,
    }
    dofile(dir .. "/" .. file .. ".lua")
    return assert(registered, "missing dissector registration for " .. file)
end

local function check(proto, wire, expected)
    local function buf(offset, size)
        assert(offset >= 0 and offset + size <= #wire, "read outside the packet")
        return {
            offset = offset, size = size,
            le_uint = function()
                local value = 0
                for i = offset + size, offset + 1, -1 do
                    value = value * 256 + wire[i]
                end
                return value
            end,
        }
    end

    local actual = {}
    local tree = {}
    function tree:le_add(name, range)
        actual[#actual + 1] = string.format("%s@%d+%d=%d", name, range.offset, range.size, range:le_uint())
    end
    function tree:add(item, range)
        if item == proto then return self end -- subtree
        assert(item == "Payload Size: 2" or item == "Trades Size: 2", "unexpected list count or big-endian field")
        self:le_add("count", range)
    end
    local info = { set = function() end, append = function() end }
    proto.dissector(buf, { cols = { info = info } }, tree)
    local trace = table.concat(actual, ", ")
    assert(trace == expected, "got " .. trace .. "\nexpected " .. expected)
end

local envelope = loadDissector("envelope")
for _, kind in ipairs({10, 42}) do
    check(envelope, {4, 0, kind, 4, 3, 2, 1},
        "envelope.length@0+2=4, envelope.kind@2+1=" .. kind .. ", trade.price@3+4=16909060")
end
check(envelope, {1, 0, 255, 7},
    "envelope.length@0+2=1, envelope.kind@2+1=255, cancel.code@3+1=7")
check(loadDissector("list_block"), {6, 0, 2, 0, 2, 1, 4, 3},
    "list_block.length@0+2=6, count@2+2=2, list_block.payload@4+2=258, list_block.payload@6+2=772")

-- Both matches must advance the offset, then consume both objects in the list.
check(loadDissector("nested_frame"), {5, 0, 7, 0, 4, 3, 2, 1, 9, 2, 0, 10, 0, 0, 0, 11, 0, 0, 0, 12},
    "nested_frame.kind@0+2=5, nested_group.code@2+2=7, nested_trade.price@4+4=16909060, " ..
    "nested_group.flags@8+1=9, count@9+2=2, nested_trade.price@11+4=10, " ..
    "nested_trade.price@15+4=11, nested_frame.tail@19+1=12")
