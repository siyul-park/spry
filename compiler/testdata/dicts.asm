; O0
func __main__.<module>
@b0:
; dicts.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0087
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; dicts.py:18
0035:	const.get 0x0002
0038:	const.get 0x0003
0041:	const.get 0x0002
0044:	i32.const 0x00000003
0049:	array.new 0x0000
0052:	local.set 0x01
0054:	local.get 0x01
0056:	const.get 0x0004
0059:	call
0060:	local.set 0x02
0062:	local.get 0x02
0064:	const.get 0x0005
0067:	call
0068:	local.set 0x03
0070:	local.get 0x03
0072:	const.get 0x0006
0075:	call
0076:	const.get 0x0007
0079:	string.concat
0080:	const.get 0x0008
0083:	call
0084:	br L0087
L0087:
0087:	nop

func __main__.count
.local 0 words
.local 1 counts
.local 4 w
@b0:
; dicts.py:2
0000:	i32.const 0x00000000
0005:	map.new 0x0001
0008:	local.set 0x01
; dicts.py:3
0010:	i32.const 0xFFFFFFFF
0015:	local.set 0x03
0017:	local.get 0x00
0019:	local.set 0x02
@b1:
L0021:
0021:	local.get 0x03
0023:	i32.const 0x00000001
0028:	i32.add
0029:	local.tee 0x03
0031:	local.get 0x02
0033:	array.len
0034:	i32.lt_s
0035:	i32.eqz
0036:	br_if L0063
@b2:
0039:	local.get 0x02
0041:	local.get 0x03
0043:	array.get
0044:	local.set 0x04
; dicts.py:4
0046:	local.get 0x01
0048:	local.get 0x04
0050:	map.lookup
0051:	swap
0052:	drop
0053:	local.set 0x05
0055:	local.get 0x05
0057:	br_if L0066
0060:	br L0116
@b3:
@b4:
L0063:
; dicts.py:8
0063:	local.get 0x01
0065:	return
@b5:
L0066:
; dicts.py:5
0066:	local.get 0x01
0068:	local.get 0x04
0070:	map.lookup
0071:	i32.eqz
0072:	br_if L0133
0075:	local.set 0x06
0077:	local.get 0x06
0079:	ref.test 0x0002
0082:	i32.eqz
0083:	br_if L0141
0086:	local.get 0x06
0088:	ref.cast 0x0002
0091:	i64.const 0x0000000000000001
0100:	i64.add_ovf_s
0101:	br_if L0140
L0104:
0104:	local.set 0x06
0106:	local.get 0x01
0108:	local.get 0x04
0110:	local.get 0x06
0112:	map.set
0113:	br L0130
@b6:
L0116:
; dicts.py:7
0116:	local.get 0x01
0118:	local.get 0x04
0120:	i64.const 0x0000000000000001
0129:	map.set
@b7:
L0130:
0130:	br L0021
L0133:
; dicts.py:5
0133:	local.get 0x04
0135:	const.get 0x0009
0138:	call
0139:	unreachable
L0140:
0140:	drop
L0141:
0141:	local.get 0x06
0143:	i64.const 0x0000000000000001
0152:	const.get 0x000A
0155:	call
0156:	br L0104

func __main__.total
.local 0 d
.local 3 t
.local 5 v
.local 5 t
@b0:
; dicts.py:13
0000:	local.get 0x00
0002:	map.len
0003:	local.set 0x02
0005:	local.get 0x00
0007:	map.iter
0008:	local.set 0x01
0010:	i64.const 0x0000000000000000
0019:	local.set 0x03
@b1:
L0021:
0021:	local.get 0x00
0023:	map.len
0024:	local.get 0x02
0026:	i32.ne
0027:	br_if L0124
0030:	local.get 0x01
0032:	const.get 0x000B
0035:	call
0036:	i32.eqz
0037:	i32.eqz
0038:	br_if L0121
@b2:
0041:	local.get 0x01
0043:	const.get 0x000C
0046:	call
0047:	local.set 0x06
0049:	local.get 0x06
0051:	ref.cast 0x0003
0054:	local.get 0x00
0056:	local.get 0x06
0058:	map.get
0059:	struct.new 0x0004
0062:	local.set 0x04
0064:	local.get 0x04
0066:	i32.const 0x00000000
0071:	struct.get
0072:	drop
0073:	local.get 0x04
0075:	i32.const 0x00000001
0080:	struct.get
0081:	local.set 0x05
; dicts.py:14
0083:	local.get 0x03
0085:	ref.test 0x0002
0088:	local.get 0x05
0090:	ref.test 0x0002
0093:	i32.and
0094:	i32.eqz
0095:	br_if L0130
0098:	local.get 0x03
0100:	ref.cast 0x0002
0103:	local.get 0x05
0105:	ref.cast 0x0002
0108:	i64.add_ovf_s
0109:	br_if L0129
L0112:
0112:	local.set 0x05
0114:	local.get 0x05
0116:	local.set 0x03
0118:	br L0021
@b3:
@b4:
L0121:
; dicts.py:15
0121:	local.get 0x03
0123:	return
L0124:
; dicts.py:13
0124:	const.get 0x000D
0127:	call
0128:	unreachable
L0129:
; dicts.py:14
0129:	drop
L0130:
0130:	local.get 0x03
0132:	local.get 0x05
0134:	const.get 0x000A
0137:	call
0138:	br L0112
; O2
func __main__.<module>
; dicts.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
0011:	br L0087
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; dicts.py:18
0035:	const.get 0x0002
0038:	const.get 0x0003
0041:	const.get 0x0002
0044:	i32.const 0x00000003
0049:	array.new 0x0000
0052:	local.set 0x01
0054:	local.get 0x01
0056:	const.get 0x0004
0059:	call
0060:	local.set 0x02
0062:	local.get 0x02
0064:	const.get 0x0005
0067:	call
0068:	local.set 0x03
0070:	local.get 0x03
0072:	const.get 0x0006
0075:	call
0076:	const.get 0x0007
0079:	string.concat
0080:	const.get 0x0008
0083:	call
0084:	br L0087
L0087:
0087:	nop

func __main__.count
; dicts.py:2
0000:	i32.const 0x00000000
0005:	map.new 0x0001
0008:	local.set 0x01
; dicts.py:3
0010:	i32.const 0xFFFFFFFF
0015:	local.set 0x03
0017:	local.get 0x00
0019:	local.set 0x02
L0021:
0021:	local.get 0x03
0023:	i32.const 0x00000001
0028:	i32.add
0029:	local.tee 0x03
0031:	local.get 0x02
0033:	array.len
0034:	i32.lt_s
0035:	i32.eqz
0036:	br_if L0063
0039:	local.get 0x02
0041:	local.get 0x03
0043:	array.get
0044:	local.set 0x04
; dicts.py:4
0046:	local.get 0x01
0048:	local.get 0x04
0050:	map.lookup
0051:	swap
0052:	drop
0053:	local.set 0x05
0055:	local.get 0x05
0057:	br_if L0066
0060:	br L0116
L0063:
; dicts.py:8
0063:	local.get 0x01
0065:	return
L0066:
; dicts.py:5
0066:	local.get 0x01
0068:	local.get 0x04
0070:	map.lookup
0071:	i32.eqz
0072:	br_if L0133
0075:	local.set 0x06
0077:	local.get 0x06
0079:	ref.test 0x0002
0082:	i32.eqz
0083:	br_if L0141
0086:	local.get 0x06
0088:	ref.cast 0x0002
0091:	i64.const 0x0000000000000001
0100:	i64.add_ovf_s
0101:	br_if L0140
L0104:
0104:	local.set 0x06
0106:	local.get 0x01
0108:	local.get 0x04
0110:	local.get 0x06
0112:	map.set
0113:	br L0130
L0116:
; dicts.py:7
0116:	local.get 0x01
0118:	local.get 0x04
0120:	i64.const 0x0000000000000001
0129:	map.set
L0130:
0130:	br L0021
L0133:
; dicts.py:5
0133:	local.get 0x04
0135:	const.get 0x0009
0138:	call
0139:	unreachable
L0140:
0140:	drop
L0141:
0141:	local.get 0x06
0143:	i64.const 0x0000000000000001
0152:	const.get 0x000A
0155:	call
0156:	br L0104

func __main__.total
; dicts.py:13
0000:	local.get 0x00
0002:	map.len
0003:	local.set 0x02
0005:	local.get 0x00
0007:	map.iter
0008:	local.set 0x01
0010:	i64.const 0x0000000000000000
0019:	local.set 0x03
L0021:
0021:	local.get 0x00
0023:	map.len
0024:	local.get 0x02
0026:	i32.ne
0027:	br_if L0124
0030:	local.get 0x01
0032:	const.get 0x000B
0035:	call
0036:	i32.eqz
0037:	i32.eqz
0038:	br_if L0121
0041:	local.get 0x01
0043:	const.get 0x000C
0046:	call
0047:	local.set 0x06
0049:	local.get 0x06
0051:	ref.cast 0x0003
0054:	local.get 0x00
0056:	local.get 0x06
0058:	map.get
0059:	struct.new 0x0004
0062:	local.set 0x04
0064:	local.get 0x04
0066:	i32.const 0x00000000
0071:	struct.get
0072:	drop
0073:	local.get 0x04
0075:	i32.const 0x00000001
0080:	struct.get
0081:	local.set 0x05
; dicts.py:14
0083:	local.get 0x03
0085:	ref.test 0x0002
0088:	local.get 0x05
0090:	ref.test 0x0002
0093:	i32.and
0094:	i32.eqz
0095:	br_if L0130
0098:	local.get 0x03
0100:	ref.cast 0x0002
0103:	local.get 0x05
0105:	ref.cast 0x0002
0108:	i64.add_ovf_s
0109:	br_if L0129
L0112:
0112:	local.set 0x05
0114:	local.get 0x05
0116:	local.set 0x03
0118:	br L0021
L0121:
; dicts.py:15
0121:	local.get 0x03
0123:	return
L0124:
; dicts.py:13
0124:	const.get 0x000D
0127:	call
0128:	unreachable
L0129:
; dicts.py:14
0129:	drop
L0130:
0130:	local.get 0x03
0132:	local.get 0x05
0134:	const.get 0x000A
0137:	call
0138:	br L0112
