import { create, createFileRegistry, type Message } from '@bufbuild/protobuf';
import type { GenMessage, GenService } from '@bufbuild/protobuf/codegenv2';
import {
	FieldDescriptorProto_Label,
	FieldDescriptorProto_Type,
	FileDescriptorProtoSchema
} from '@bufbuild/protobuf/wkt';

const message = (name: string) => ({
	name,
	field: [
		{
			name: 'text',
			number: 1,
			label: FieldDescriptorProto_Label.OPTIONAL,
			type: FieldDescriptorProto_Type.STRING,
			jsonName: 'text'
		}
	]
});

const method = (name: string) => ({
	name,
	inputType: '.testkit.v1.Text',
	outputType: '.testkit.v1.Text'
});

const registry = createFileRegistry(
	create(FileDescriptorProtoSchema, {
		name: 'testkit/v1/test.proto',
		package: 'testkit.v1',
		syntax: 'proto3',
		messageType: [message('Text')],
		service: [
			{ name: 'TestService', method: [method('GetStatus'), method('Ping'), method('Save')] }
		]
	}),
	() => undefined
);

export type Text = Message<'testkit.v1.Text'> & { text: string };
export const TextSchema = registry.getMessage('testkit.v1.Text') as unknown as GenMessage<Text>;

type Unary = { methodKind: 'unary'; input: typeof TextSchema; output: typeof TextSchema };

/** A service for the stub API: GetStatus is public, Ping needs a session, Save needs a session and is replayable. */
export const TestService = registry.getService('testkit.v1.TestService') as unknown as GenService<{
	getStatus: Unary;
	ping: Unary;
	save: Unary;
}>;
